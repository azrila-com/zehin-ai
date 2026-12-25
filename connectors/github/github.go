package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/connectors/bridge"
)

const (
	server = "https://api.githubcopilot.com/mcp/"
	rest   = "https://api.github.com"
)

var reads = strings.Fields(`
	actions_get actions_list get_commit get_file_blame get_file_contents get_job_logs get_label get_latest_release
	get_me get_release_by_tag get_repository_tree get_tag get_team_members get_teams issue_read list_branches
	list_commits list_issues list_label list_pull_requests list_releases list_repository_collaborators list_tags
	pull_request_read search_code search_commits search_issues search_pull_requests search_users
`)

var unscoped = []string{"get_me", "get_teams", "get_team_members", "search_users"}

var searches = []string{"search_code", "search_commits", "search_issues", "search_pull_requests"}

var hidden = []string{
	"search_repositories", "search_orgs", "create_repository", "fork_repository", "delete_repository", "ui_get",
	"list_issue_types", "list_issue_fields",
}

var named = regexp.MustCompile(`\brepo:([\w.-]+/[\w.-]+)`)

type repository struct {
	Name string `json:"full_name"`
}

func init() {
	connectors.Register(&connectors.Connector{
		Name:  "github",
		Label: "GitHub",
		About: "Repositories, pull requests, issues and workflow runs.",
		Fields: []connectors.Field{{
			Name:   "token",
			Label:  "Personal access token",
			Help:   "Create a token in GitHub, Settings, Developer settings. A fine-grained token needs the repositories that Zehin AI can use, with read and write access to Contents, Issues and Pull requests. A classic token needs the repo scope.",
			Secret: true,
		}},
		Open:     open,
		Identify: identify,
		Describe: describe,
		Resource: &connectors.Resource{Label: "Repositories", One: "repository", List: list, Targets: targets},
		Events:   events,
		Host:     &connectors.Host{Remote: remote},
	})
}

func open(ctx context.Context, account connectors.Account) (connectors.Session, error) {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+account.Settings["token"])
	header.Set("X-MCP-Toolsets", "context,repos,issues,pull_requests,users,actions")
	header.Set("X-MCP-Exclude-Tools", strings.Join(hidden, ","))

	return bridge.HTTP(ctx, server, header, func(tool *connectors.Tool) bool {
		tool.Read = slices.Contains(reads, tool.Name)
		return !slices.Contains(hidden, tool.Name)
	})
}

func identify(ctx context.Context, account connectors.Account) (string, error) {
	var user struct {
		Login string `json:"login"`
	}

	err := connectors.Fetch(ctx, rest+"/user", signed(account), &user)
	return user.Login, err
}

func describe(tool string, inputs json.RawMessage) (where, content string) {
	where = connectors.Pick(inputs, "repo")
	if owner := connectors.Pick(inputs, "owner"); owner != "" && where != "" {
		where = owner + "/" + where
	}

	if number := connectors.Pick(inputs, "issue_number", "pullNumber", "pull_number"); number != "" {
		where += " #" + number
	}

	return where, connectors.Pick(inputs, "body", "comment", "title", "message")
}

func list(ctx context.Context, account connectors.Account, search string) ([]connectors.Item, error) {
	var found []repository

	if strings.Contains(search, "/") {
		var exact repository
		if connectors.Fetch(ctx, rest+"/repos/"+search, signed(account), &exact) == nil {
			found = append(found, exact)
		}
	}

	var recent []repository
	if err := connectors.Fetch(ctx, rest+"/user/repos?per_page=100&sort=pushed", signed(account), &recent); err != nil {
		return nil, err
	}

	items := []connectors.Item{}
	for _, repository := range append(found, recent...) {
		listed := slices.ContainsFunc(items, func(item connectors.Item) bool { return item.ID == repository.Name })

		if !listed && strings.Contains(strings.ToLower(repository.Name), strings.ToLower(search)) {
			items = append(items, connectors.Item{ID: repository.Name, Label: repository.Name})
		}
	}

	return items, nil
}

func targets(tool string, inputs json.RawMessage) ([]string, error) {
	owner, repo := connectors.Pick(inputs, "owner"), connectors.Pick(inputs, "repo")

	switch {
	case owner != "" && repo != "":
		return []string{owner + "/" + repo}, nil

	case slices.Contains(unscoped, tool):
		return nil, nil

	case slices.Contains(searches, tool):
		var repositories []string
		for _, match := range named.FindAllStringSubmatch(connectors.Pick(inputs, "query"), -1) {
			repositories = append(repositories, match[1])
		}

		if len(repositories) == 0 {
			return nil, errors.New("this project can search only its selected repositories. Add repo:owner/name to the query for each repository to search")
		}

		return repositories, nil
	}

	return nil, errors.New("this tool cannot be limited to the selected repositories. Give owner and repo")
}

func remote(account connectors.Account, resource string) (string, string) {
	login := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + account.Settings["token"]))

	return "https://github.com/" + (&url.URL{Path: resource}).EscapedPath() + ".git", "Authorization: Basic " + login
}

func signed(account connectors.Account) http.Header {
	return http.Header{
		"Authorization":        {"Bearer " + account.Settings["token"]},
		"Accept":               {"application/vnd.github+json"},
		"X-Github-Api-Version": {"2022-11-28"},
	}
}
