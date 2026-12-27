package core

import (
	"archive/tar"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/providers"
)

const (
	environments  = "environment"
	workFolder    = "/work"
	filesFolder   = "/files"
	insideUser    = "zehin"
	dockerStarter = "zehin-docker"
	spare         = "-new"
	kept          = "-old"
	replaced      = "Your environment did not start any more, so the server made a new one. The repositories are cloned again on your branch with the commits that the server saved. Changes that you did not commit, installed packages and other files of the old environment are not in the new one. The server keeps the old environment as the stopped container %s until this thread is resolved, and the owner can copy files out of it on the host. Say this in your report."
)

type Environment struct {
	Network   string   `json:"network" enum:"limited,full,none" doc:"Limited allows package registries and the listed domains. Full allows any domain. None allows no outbound access."`
	Domains   []string `json:"domains" nullable:"false" doc:"More domains for Limited network access"`
	Variables string   `json:"variables" doc:"One NAME=value on each line"`
	Setup     string   `json:"setup" doc:"Commands that run one time before the first thread. The result is saved for later threads."`
}

type environmentOutput struct {
	Body Environment
}

type environmentInput struct {
	Project uuid.UUID `path:"project"`
	Body    Environment
}

func (c *Core) registerEnvironments(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-environment",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/environment",
		Summary:     "Get the environment setting of a project",
	}, c.getEnvironment)

	huma.Register(api, huma.Operation{
		OperationID:   "set-environment",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/environment",
		Summary:       "Change the environment setting. New threads use it. A running thread keeps its setting.",
		DefaultStatus: http.StatusNoContent,
	}, c.setEnvironment)

	huma.Register(api, huma.Operation{
		OperationID:   "rebuild-environment",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/environment/rebuild",
		Summary:       "Run the setup script again for the next thread and save a new result",
		DefaultStatus: http.StatusNoContent,
	}, c.rebuildEnvironment)
}

func (c *Core) getEnvironment(ctx context.Context, in *projectID) (*environmentOutput, error) {
	project, err := c.project(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	return &environmentOutput{Body: Environment{
		Network:   project.Network,
		Domains:   project.Domains,
		Variables: project.Variables,
		Setup:     project.Setup,
	}}, nil
}

func (c *Core) setEnvironment(ctx context.Context, in *environmentInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	err := c.queries.SetProjectEnvironment(ctx, db.SetProjectEnvironmentParams{
		ID:        in.Project,
		Network:   in.Body.Network,
		Domains:   in.Body.Domains,
		Variables: in.Body.Variables,
		Setup:     in.Body.Setup,
	})
	if err != nil {
		return nil, err
	}

	c.events.Changed(path(in.Project, "/environment"))
	return nil, nil
}

func (c *Core) rebuildEnvironment(ctx context.Context, in *projectID) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	return nil, c.queries.RebuildProjectEnvironment(ctx, in.Project)
}

func (c *Core) launchInEnvironment(ctx context.Context, r *run, spec box.Spec) (*box.Process, error) {
	container, note, err := c.environment(ctx, r)
	if err != nil {
		return nil, err
	}

	if note != "" {
		c.notice(ctx, db.AddNoticeParams{ProjectID: r.conv.project, ThreadID: r.conv.thread, Body: note, StepID: &r.step.ID})
		spec.Input += "\nNote from the server:\n" + note + "\n"
	}

	spec.Dir = workFolder
	spec.User = insideUser
	spec.Env = append(spec.Env, c.surroundings(r.project, r.thread.Secret)...)

	return c.box.Exec(ctx, container, spec)
}

func (c *Core) leaveEnvironment(ctx context.Context, r *run) {
	container := environmentName(r.thread.ID)

	if err := c.saveCommits(ctx, container, r.project, *r.thread); err != nil {
		c.leave(ctx, r.conv, "Your commits were not saved on the server after this step: "+err.Error())
	}

	c.box.Stop(ctx, container)
	c.changedThreads(r.project.ID)
}

func (c *Core) environment(ctx context.Context, r *run) (name, note string, err error) {
	name = environmentName(r.thread.ID)

	failed, _ := c.stuck.LoadAndDelete(r.thread.ID)
	starts, _ := failed.(int)

	if c.box.Running(ctx, name) {
		return name, "", nil
	}
	if !c.box.Exists(ctx, name) {
		return name, "", c.createEnvironment(ctx, r, name)
	}

	err = c.wakeUp(ctx, name, r.project, r.thread.Secret)
	if err == nil || c.box.Running(ctx, name) || !c.box.Exists(ctx, name) {
		return name, "", err
	}

	if starts+1 >= maxAttempts {
		err = c.replaceEnvironment(ctx, r, name, err)
	}
	if err != nil {
		c.stuck.Store(r.thread.ID, starts+1)
		return "", "", err
	}

	return name, fmt.Sprintf(replaced, name+kept), nil
}

func (c *Core) createEnvironment(ctx context.Context, r *run, name string) error {
	image, err := c.prepared(ctx, r.project)
	if err != nil {
		return err
	}

	spec := c.shape(name, image, r.project)
	spec.Labels["zehin.thread"] = r.thread.ID.String()
	spec.Mounts = append([]box.Mount{
		{Source: c.stateFolder(r.conv), Target: "/state"},
		{Source: c.providers.Folder(), Target: providers.Folder, ReadOnly: true},
		{Source: c.treeFolder(r.project.ID), Target: filesFolder, ReadOnly: true},
	}, c.providers.SignIns()...)

	if err := os.MkdirAll(c.treeFolder(r.project.ID), 0o755); err != nil {
		return err
	}
	if _, err := c.box.Create(ctx, spec); err != nil {
		return err
	}

	err = c.wakeUp(ctx, name, r.project, r.thread.Secret)
	if err == nil {
		c.changedThreads(r.project.ID)
		err = c.clone(ctx, name, r.project, *r.thread)
	}
	if err != nil {
		c.box.Remove(ctx, name)
	}

	return err
}

func (c *Core) replaceEnvironment(ctx context.Context, r *run, name string, cause error) error {
	c.box.Remove(ctx, name+spare)

	if err := c.createEnvironment(ctx, r, name+spare); err != nil {
		return fmt.Errorf("%w. A new environment did not start either: %v", cause, err)
	}

	c.box.Remove(ctx, name+kept)

	err := c.box.Rename(ctx, name, name+kept)
	if err == nil {
		if err = c.box.Rename(ctx, name+spare, name); err != nil {
			c.box.Rename(ctx, name+kept, name)
		}
	}
	if err != nil {
		c.box.Remove(ctx, name+spare)
		return fmt.Errorf("%w. A new environment did not take its place: %v", cause, err)
	}

	slog.Warn("environment replaced, because it did not start", "project", r.project.ID, "thread", r.thread.ID, "kept", name+kept, "error", cause)

	return nil
}

func (c *Core) wakeUp(ctx context.Context, name string, project db.Project, secret string) error {
	if err := c.box.Start(ctx, name); err != nil {
		return err
	}

	_, err := c.box.Do(ctx, name, box.Spec{User: "root", Env: c.surroundings(project, secret), Command: []string{dockerStarter}})
	return err
}

func (c *Core) shape(name, image string, project db.Project) box.Spec {
	network := c.config.OpenNetwork
	if project.Network != "full" {
		network = cmp.Or(c.config.ClosedNetwork, c.config.OpenNetwork)
	}

	return box.Spec{
		Name:    name,
		Image:   image,
		Network: network,
		Command: []string{"sleep", "infinity"},
		Runtime: c.config.Runtime,
		Keep:    true,
		Labels:  map[string]string{"zehin.project": project.ID.String()},
	}
}

func (c *Core) surroundings(project db.Project, secret string) []string {
	gateway, _ := url.Parse(c.config.Gateway)

	env := []string{"HOME=/home/" + insideUser, "ZEHIN_FILES=" + filesFolder}

	for line := range strings.Lines(project.Variables) {
		if name, _, found := strings.Cut(strings.TrimSpace(line), "="); found && name != "" {
			env = append(env, strings.TrimSpace(line))
		}
	}

	if project.Network == "full" {
		return env
	}

	proxy := (&url.URL{Scheme: "http", User: url.UserPassword("thread", secret), Host: gateway.Host}).String()
	direct := gateway.Hostname() + ",localhost,127.0.0.1"

	return append(env,
		"HTTP_PROXY="+proxy, "HTTPS_PROXY="+proxy, "NO_PROXY="+direct,
		"http_proxy="+proxy, "https_proxy="+proxy, "no_proxy="+direct,
	)
}

func (c *Core) prepared(ctx context.Context, project db.Project) (string, error) {
	base, err := c.box.Image(ctx, c.config.EnvImage)
	if err != nil {
		return "", err
	}

	if strings.TrimSpace(project.Setup) == "" {
		return c.config.EnvImage, nil
	}

	sum := sha256.Sum256(fmt.Append(nil, base, project.Network, project.Domains, project.Setup, project.Rebuilds))
	cache := "zehin-setup:" + project.ID.String() + "-" + hex.EncodeToString(sum[:8])

	building := c.builders.of(project.ID)
	building.Lock()
	defer building.Unlock()

	if c.box.HasImage(ctx, cache) {
		return cache, nil
	}

	if err := c.build(ctx, project, cache); err != nil {
		return "", err
	}

	if project.Cache != "" && project.Cache != cache {
		c.box.Forget(ctx, project.Cache)
	}

	return cache, c.queries.SetProjectCache(ctx, db.SetProjectCacheParams{ID: project.ID, Cache: cache})
}

func (c *Core) build(ctx context.Context, project db.Project, cache string) error {
	name := "zehin-setup-" + project.ID.String()
	secret := c.setupSecret(project.ID)

	c.box.Remove(ctx, name)

	if _, err := c.box.Create(ctx, c.shape(name, c.config.EnvImage, project)); err != nil {
		return err
	}
	defer c.box.Remove(ctx, name)

	if err := c.wakeUp(ctx, name, project, secret); err != nil {
		return err
	}

	_, err := c.box.Do(ctx, name, box.Spec{
		User:    insideUser,
		Dir:     workFolder,
		Env:     c.surroundings(project, secret),
		Command: []string{"bash", "-lc", project.Setup},
	})
	if err != nil {
		return fmt.Errorf("the setup script of the project failed: %w", err)
	}

	if err := c.box.Stop(ctx, name); err != nil {
		return err
	}

	return c.box.Commit(ctx, name, cache)
}

func (c *Core) showFiles(ctx context.Context, project uuid.UUID) error {
	changing := c.trees.of(project)
	changing.Lock()
	defer changing.Unlock()

	files, err := c.queries.Files(ctx, project)
	if err != nil {
		return err
	}

	tree := c.treeFolder(project)
	if err := os.MkdirAll(tree, 0o755); err != nil {
		return err
	}

	return mirror(tree, arrange(files, func(file uuid.UUID) string { return c.filePath(project, file) }))
}

func (c *Core) refreshFiles(ctx context.Context, project uuid.UUID) {
	if err := c.showFiles(context.WithoutCancel(ctx), project); err != nil {
		slog.Error("files in the environments are not up to date", "project", project, "error", err)
	}
}

func (c *Core) showAllFiles(ctx context.Context) error {
	projects, err := c.queries.Projects(ctx)
	if err != nil {
		return err
	}

	for _, project := range projects {
		c.refreshFiles(ctx, project.ID)
	}

	return nil
}

func (c *Core) deliverFile(ctx context.Context, r *run, inside string) (string, error) {
	if !filepath.IsAbs(inside) {
		inside = filepath.Join(workFolder, inside)
	}

	archive, err := c.box.Take(ctx, environmentName(r.thread.ID), inside)
	if err != nil {
		return "", fmt.Errorf("the file %s was not found in the environment", inside)
	}
	defer archive.Close()

	content := tar.NewReader(archive)

	entry, err := content.Next()
	if err != nil || entry.Typeflag != tar.TypeReg {
		return "", errors.New("give the path of one file, not of a folder")
	}
	if entry.Size > maxFile {
		return "", errors.New("one file can be 100 MB at most")
	}

	file := db.SaveFileParams{
		ID:        uuid.New(),
		ProjectID: r.project.ID,
		Name:      filepath.Base(inside),
		MediaType: mime.TypeByExtension(filepath.Ext(inside)),
		ThreadID:  &r.thread.ID,
	}

	file.Size, err = c.store(r.project.ID, file.ID, io.LimitReader(content, maxFile))
	if err == nil {
		_, err = c.queries.SaveFile(ctx, file)
	}
	if err != nil {
		os.Remove(c.filePath(r.project.ID, file.ID))
		return "", err
	}

	c.refreshFiles(ctx, r.project.ID)
	c.events.Changed(path(r.project.ID, ""))

	link := fmt.Sprintf("[%s](/api/projects/%s/files/%s/content)", file.Name, r.project.ID, file.ID)
	if strings.HasPrefix(file.MediaType, "image/") {
		link = "!" + link
	}

	return fmt.Sprintf("The file is delivered. The owner sees it in this thread and in Context, Files. Its id is %s. To show it in a message, write this Markdown: %s", file.ID, link), nil
}

func (c *Core) removeEnvironment(ctx context.Context, thread db.Thread) {
	if thread.Environment {
		for _, other := range []string{"", spare, kept} {
			c.box.Remove(ctx, environmentName(thread.ID)+other)
		}
		c.stuck.Delete(thread.ID)
	}
}

func (c *Core) discard(ctx context.Context, project uuid.UUID) {
	containers, _ := c.box.Labeled(ctx, "zehin.project="+project.String())
	for _, container := range containers {
		c.box.Remove(ctx, container)
	}

	if row, err := c.queries.Project(ctx, project); err == nil && row.Cache != "" {
		c.box.Forget(ctx, row.Cache)
	}
}

func (c *Core) treeFolder(project uuid.UUID) string {
	return filepath.Join(c.config.Data, "projects", project.String(), "tree")
}

func (c *Core) setupSecret(project uuid.UUID) string {
	sum := sha256.Sum256([]byte("setup" + project.String() + c.config.Data))
	return hex.EncodeToString(sum[:])
}

func environmentName(thread uuid.UUID) string {
	return "zehin-env-" + thread.String()
}
