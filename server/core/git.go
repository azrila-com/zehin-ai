package core

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
)

const (
	publishTool = "publish_branch"
	freshFor    = time.Minute
)

type Repository struct {
	Account   uuid.UUID  `json:"account"`
	Resource  string     `json:"resource"`
	Published string     `json:"published,omitempty"`
	From      *uuid.UUID `json:"from,omitempty"`
	Start     string     `json:"start,omitempty"`
}

type Code struct {
	Repository string `json:"repository"`
	Published  bool   `json:"published" doc:"True when the code host has the saved commits of the branch"`
}

type mirrors struct {
	mu      sync.Mutex
	fetched map[string]time.Time
}

var plain = regexp.MustCompile(`[^a-z0-9]+`)

func (c *Core) serveGit(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("thread"))
	_, secret, _ := r.BasicAuth()

	thread, found := c.queries.Thread(r.Context(), id)
	if err != nil || found != nil || thread.Secret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(thread.Secret)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="Zehin AI"`)
		http.Error(w, "This address needs the credential of its thread.", http.StatusUnauthorized)
		return
	}

	if strings.Contains(r.URL.Path, "..") {
		http.NotFound(w, r)
		return
	}

	if r.URL.Query().Get("service") == "git-upload-pack" {
		if project, err := c.queries.Project(r.Context(), thread.ProjectID); err == nil {
			c.prepareRepositories(r.Context(), project, thread)
		}
	}

	r.TransferEncoding = nil

	served := &cgi.Handler{
		Path: c.git,
		Args: []string{"http-backend"},
		Root: "/git/" + thread.ID.String(),
		Env: []string{
			"GIT_PROJECT_ROOT=" + c.threadGit(thread),
			"GIT_HTTP_EXPORT_ALL=1",
			"REMOTE_USER=thread",
		},
	}
	served.ServeHTTP(w, r)
}

func (c *Core) prepareRepositories(ctx context.Context, project db.Project, thread db.Thread) error {
	for _, repository := range repositoriesOf(thread) {
		account, err := c.queries.Account(ctx, repository.Account)
		if err != nil {
			return fmt.Errorf("the account for %s is no longer on this server", repository.Resource)
		}

		selected, err := c.queries.ProjectResources(ctx, project.ID)
		if err != nil {
			return err
		}
		if len(missing(selected, account.ID, []string{repository.Resource})) > 0 {
			return fmt.Errorf("the repository %s is not selected for this project", repository.Resource)
		}

		mirror, err := c.mirror(ctx, account, repository.Resource)
		if err != nil {
			return err
		}

		saved := filepath.Join(c.threadGit(thread), repository.Resource+".git")
		if _, err := os.Stat(saved); err != nil {
			if err := os.MkdirAll(filepath.Dir(saved), 0o755); err != nil {
				return err
			}
			if _, err := c.runGit(ctx, "", nil, "clone", "--bare", mirror, saved); err != nil {
				return err
			}

			if repository.From != nil {
				earlier := filepath.Join(c.gitFolder(project.ID, *repository.From), repository.Resource+".git")
				if _, err := c.runGit(ctx, saved, nil, "fetch", earlier, "refs/heads/"+repository.Start+":refs/heads/"+thread.Branch); err != nil {
					return err
				}
			}

			continue
		}

		if _, err := c.runGit(ctx, saved, nil, "fetch", mirror, "+refs/heads/*:refs/heads/*", "^refs/heads/"+thread.Branch); err != nil {
			return err
		}
	}

	return nil
}

func (c *Core) mirror(ctx context.Context, account db.Account, resource string) (string, error) {
	connector, known := connectors.Find(account.Connector)
	if !known || connector.Host == nil {
		return "", fmt.Errorf("the connector of %s cannot copy repositories", resource)
	}

	address, header := connector.Host.Remote(accountOf(account), resource)
	mirror := filepath.Join(c.config.Data, "git", account.ID.String(), resource+".git")

	c.mirrors.mu.Lock()
	defer c.mirrors.mu.Unlock()

	if c.mirrors.fetched == nil {
		c.mirrors.fetched = map[string]time.Time{}
	}
	if time.Since(c.mirrors.fetched[mirror]) < freshFor {
		return mirror, nil
	}

	var err error
	if _, missing := os.Stat(mirror); missing != nil {
		_, err = c.runGit(ctx, "", signIn(header), "clone", "--mirror", address, mirror)
	} else {
		_, err = c.runGit(ctx, mirror, signIn(header), "fetch", "--prune", "origin")
	}
	if err != nil {
		return "", fmt.Errorf("the server could not copy %s from the code host: %w", resource, err)
	}

	c.mirrors.fetched[mirror] = time.Now()
	return mirror, nil
}

func (c *Core) clone(ctx context.Context, container string, project db.Project, thread db.Thread) error {
	repositories := repositoriesOf(thread)
	if len(repositories) == 0 {
		return nil
	}

	if err := c.prepareRepositories(ctx, project, thread); err != nil {
		return err
	}

	gateway, _ := url.Parse(c.config.Gateway)
	gateway.User = url.UserPassword("thread", thread.Secret)

	for _, repository := range repositories {
		folder := filepath.Join(workFolder, filepath.Base(repository.Resource))
		remote := gateway.JoinPath("git", thread.ID.String(), repository.Resource+".git").String()

		script := `git clone -q "$1" "$2" && cd "$2" && git config user.name "Zehin AI" && git config user.email "zehin@localhost" && (git checkout -q "$3" 2>/dev/null || git checkout -q -b "$3")`

		_, err := c.box.Do(ctx, container, box.Spec{
			User:    insideUser,
			Dir:     workFolder,
			Env:     c.surroundings(project, thread.Secret),
			Command: []string{"sh", "-c", script, "clone", remote, folder, thread.Branch},
		})
		if err != nil {
			return fmt.Errorf("the clone of %s failed: %w", repository.Resource, err)
		}
	}

	return nil
}

func (c *Core) saveCommits(ctx context.Context, container string, project db.Project, thread db.Thread) error {
	for _, repository := range repositoriesOf(thread) {
		folder := filepath.Join(workFolder, filepath.Base(repository.Resource))
		script := `cd "$1" 2>/dev/null || exit 0; git rev-parse -q --verify "refs/heads/$2" >/dev/null || exit 0; git push -q --force origin "$2:$2"`

		_, err := c.box.Do(ctx, container, box.Spec{
			User:    insideUser,
			Env:     c.surroundings(project, thread.Secret),
			Command: []string{"sh", "-c", script, "save", folder, thread.Branch},
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func (c *Core) publish(ctx context.Context, conv conversation, account db.Account, inputs json.RawMessage) (connectors.Result, error) {
	wanted := connectors.Pick(inputs, "repository")

	thread, err := c.queries.Thread(ctx, *conv.thread)
	if err != nil {
		return connectors.Result{}, err
	}

	repositories := repositoriesOf(thread)
	index := slices.IndexFunc(repositories, func(repository Repository) bool {
		return strings.EqualFold(repository.Resource, wanted) && repository.Account == account.ID
	})
	if index < 0 {
		return connectors.Result{}, fmt.Errorf("this thread has no clone of %s", wanted)
	}

	connector, _ := connectors.Find(account.Connector)
	address, header := connector.Host.Remote(accountOf(account), repositories[index].Resource)
	saved := filepath.Join(c.threadGit(thread), repositories[index].Resource+".git")

	head, err := c.runGit(ctx, saved, nil, "rev-parse", "refs/heads/"+thread.Branch)
	if err != nil {
		return connectors.Result{Failed: true, Text: "The server has no saved commits on the branch " + thread.Branch + ". Commit your work first. Commits are saved when a step ends."}, nil
	}

	if output, err := c.runGit(ctx, saved, signIn(header), "push", address, "refs/heads/"+thread.Branch+":refs/heads/"+thread.Branch); err != nil {
		return connectors.Result{Failed: true, Text: "The code host refused the branch: " + output + err.Error()}, nil
	}

	repositories[index].Published = strings.TrimSpace(head)
	encoded, _ := json.Marshal(repositories)

	if err := c.queries.SetThreadRepositories(ctx, db.SetThreadRepositoriesParams{ID: thread.ID, Repositories: encoded}); err != nil {
		return connectors.Result{}, err
	}

	c.changedThreads(thread.ProjectID)
	return connectors.Result{Text: fmt.Sprintf("The branch %s is on the code host in %s.", thread.Branch, repositories[index].Resource)}, nil
}

func (c *Core) code(ctx context.Context, thread db.Thread) []Code {
	states := []Code{}

	for _, repository := range repositoriesOf(thread) {
		saved := filepath.Join(c.threadGit(thread), repository.Resource+".git")
		head, _ := c.runGit(ctx, saved, nil, "rev-parse", "-q", "--verify", "refs/heads/"+thread.Branch)

		states = append(states, Code{
			Repository: repository.Resource,
			Published:  repository.Published != "" && repository.Published == strings.TrimSpace(head),
		})
	}

	return states
}

func (c *Core) publication(ctx context.Context, thread db.Thread) string {
	var text strings.Builder

	for _, state := range c.code(ctx, thread) {
		if state.Published {
			fmt.Fprintf(&text, " The branch %s of %s is published to the code host.", thread.Branch, state.Repository)
			continue
		}

		fmt.Fprintf(&text, " The branch %s of %s is not published to the code host. Its commits stay on this server.", thread.Branch, state.Repository)
	}

	return text.String()
}

func (c *Core) runGit(ctx context.Context, folder string, env []string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, c.git, args...)
	command.Dir = folder
	command.Env = append(os.Environ(), append(env, "GIT_TERMINAL_PROMPT=0")...)

	output, err := command.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(output)))
	}

	return string(output), nil
}

func (c *Core) threadGit(thread db.Thread) string {
	return c.gitFolder(thread.ProjectID, thread.ID)
}

func (c *Core) gitFolder(project, thread uuid.UUID) string {
	return filepath.Join(c.config.Data, "projects", project.String(), "git", thread.String())
}

func signIn(header string) []string {
	return []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=" + header}
}

func repositoriesOf(thread db.Thread) []Repository {
	var repositories []Repository
	json.Unmarshal(thread.Repositories, &repositories)

	return repositories
}

func branchFor(name string) string {
	slug := strings.Trim(plain.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}

	return "zehin/" + strings.Trim(slug+"-"+strings.ToLower(rand.Text()[:6]), "-")
}
