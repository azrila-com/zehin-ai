package jira

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/connectors/bridge"
)

const (
	server = "https://mcp.atlassian.com/v2/mcp?tools=all"
	guide  = "https://support.atlassian.com/atlassian-ai-gateway/docs/configure-authentication-via-api-token/"
)

var reads = strings.Fields(`
	atlassianUserInfo getAccessibleAtlassianResources getContentFormatGuide searchJiraIssuesUsingJql
	getJiraIssue listJiraProjects listJiraProjectIssueTypesMetadata getJiraIssueTypeMetaWithFields
	listJiraIssueTransitions listJiraIssueLinkTypes listJiraIssueRemoteIssueLinks listJiraIssueWorklogs
	lookupJiraAccountId listJiraIssueAssignableUsers listJiraIssueComments listJiraIssueChangelogs
	getJiraCurrentUser getJiraUser listJiraStatuses listJiraProjectComponents getJiraProjectVersions
	getJiraProjectVersionRelatedWork listJiraBoards getJiraBoardConfig getJiraBoardIssueData
	getJiraBoardSprintData listJiraBoardSprints listJiraFilters listJiraDashboards getJiraEntityProperty
	downloadJiraIssueAttachment
`)

var writes = strings.Fields(`
	createJiraIssue editJiraIssue transitionJiraIssue addOrEditJiraIssueComment addOrEditJiraIssueWorklog
	createJiraIssueLink manageJiraProjectVersion manageJiraProjectVersionRelatedWork manageJiraSprint
	createJiraBoard watchJiraIssue uploadAttachmentToJiraIssue editJiraEntityProperty
	createJiraIssueRemoteIssueLink convertJiraIssueHierarchy
`)

type session struct {
	*bridge.Session
}

type delivery struct {
	Event string `json:"webhookEvent"`

	User *person `json:"user"`

	Issue *struct {
		Key    string `json:"key"`
		Fields struct {
			Summary string `json:"summary"`
		} `json:"fields"`
	} `json:"issue"`

	Comment *struct {
		Body   json.RawMessage `json:"body"`
		Author *person         `json:"author"`
		Editor *person         `json:"updateAuthor"`
	} `json:"comment"`
}

type person struct {
	ID   string `json:"accountId"`
	Name string `json:"displayName"`
}

func init() {
	connectors.Register(&connectors.Connector{
		Name:  "jira",
		Label: "Jira",
		About: "Work items, comments, transitions and boards of a Jira Cloud site.",
		Fields: []connectors.Field{
			{Name: "site", Label: "Site address", Help: "For example https://example.atlassian.net"},
			{Name: "email", Label: "Email of the Atlassian account"},
			{
				Name:   "token",
				Label:  "API token",
				Help:   "Create it at id.atlassian.com, Security, API tokens. Choose Create API token with scopes and select the Jira scopes of the Atlassian MCP server. A token without scopes gets no Jira tools. An organization admin must allow API tokens for the Atlassian MCP server.",
				Guide:  guide,
				Secret: true,
			},
		},
		Open:     open,
		Identify: identify,
		Describe: describe,
		Events: &connectors.Events{
			Help:   "In Jira, open Settings, System, WebHooks as an administrator. Create a webhook with this address and choose Generate secret. Then paste that secret here.",
			Given:  true,
			Kinds:  []string{"jira:issue_created", "jira:issue_updated", "jira:issue_deleted", "comment_created", "comment_updated"},
			Verify: verify,
			Read:   read,
		},
	})
}

func open(ctx context.Context, account connectors.Account) (connectors.Session, error) {
	opened, err := bridge.HTTP(ctx, server, signed(account), func(tool *connectors.Tool) bool {
		tool.Read = slices.Contains(reads, tool.Name)
		return true
	})
	if err != nil {
		return nil, err
	}

	return session{opened}, nil
}

func (s session) Tools(ctx context.Context) ([]connectors.Tool, error) {
	offered, err := s.Session.Tools(ctx)
	if err != nil {
		return nil, err
	}

	tools := slices.DeleteFunc(slices.Clone(offered), func(tool connectors.Tool) bool {
		return !tool.Read && !slices.Contains(writes, tool.Name)
	})
	if len(tools) == 0 {
		return nil, fmt.Errorf("Atlassian offers no Jira tools to this API token (other tools offered: %d). The token needs the Jira scopes of the Atlassian MCP server, and an organization admin must allow API tokens for that server", len(offered))
	}

	return tools, nil
}

func identify(ctx context.Context, account connectors.Account) (string, error) {
	if id := profile(ctx, account); id != "" {
		return id, nil
	}

	header := signed(account)
	header.Set("Accept", "application/json")

	var me person

	err := connectors.Fetch(ctx, strings.TrimSuffix(account.Settings["site"], "/")+"/rest/api/3/myself", header, &me)
	return me.ID, err
}

func profile(ctx context.Context, account connectors.Account) string {
	opened, err := open(ctx, account)
	if err != nil {
		return ""
	}
	defer opened.Close()

	answer, err := opened.Call(ctx, "atlassianUserInfo", json.RawMessage(`{}`))
	if err != nil || answer.Failed {
		return ""
	}

	return connectors.Pick(json.RawMessage(answer.Text), "account_id", "accountId")
}

func describe(tool string, inputs json.RawMessage) (where, content string) {
	where = connectors.Pick(inputs, "issueIdOrKey", "issueKey", "projectKey")

	return where, connectors.Pick(inputs, "commentBody", "comment", "summary", "description", "body")
}

func verify(secret string, header http.Header, body []byte) error {
	method, signature, _ := strings.Cut(header.Get("X-Hub-Signature"), "=")
	if method != "sha256" || !connectors.Signed(secret, body, signature) {
		return errors.New("the signature does not match")
	}

	return nil
}

func read(header http.Header, body []byte) (connectors.Event, error) {
	var sent delivery
	if err := json.Unmarshal(body, &sent); err != nil {
		return connectors.Event{}, err
	}

	event := connectors.Event{ID: header.Get("X-Atlassian-Webhook-Identifier"), Kind: sent.Event}

	actor := sent.User
	if sent.Comment != nil {
		actor = cmp.Or(sent.Comment.Editor, sent.Comment.Author, sent.User)
	}
	if actor != nil {
		event.Actor = actor.ID
		event.Summary = "By " + actor.Name + ". "
	}

	if sent.Issue != nil {
		event.Summary += fmt.Sprintf("Work item %s: %s. ", sent.Issue.Key, sent.Issue.Fields.Summary)
	}
	if sent.Comment != nil {
		event.Summary += "Comment: " + short(string(sent.Comment.Body))
	}

	return event, nil
}

func signed(account connectors.Account) http.Header {
	login := base64.StdEncoding.EncodeToString([]byte(account.Settings["email"] + ":" + account.Settings["token"]))

	return http.Header{"Authorization": {"Basic " + login}}
}

func short(text string) string {
	runes := []rune(text)
	if len(runes) <= 500 {
		return text
	}

	return string(runes[:500]) + "…"
}
