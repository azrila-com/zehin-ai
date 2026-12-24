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

const server = "https://mcp.atlassian.com/v2/mcp?tools=all"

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
				Help:   "Create it at id.atlassian.com, Security, API tokens. An organization admin must allow API tokens for the Atlassian MCP server.",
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
	return bridge.HTTP(ctx, server, signed(account), func(tool *connectors.Tool) bool {
		tool.Read = slices.Contains(reads, tool.Name)
		return tool.Read || slices.Contains(writes, tool.Name)
	})
}

func identify(ctx context.Context, account connectors.Account) (string, error) {
	var me person

	err := connectors.Fetch(ctx, strings.TrimSuffix(account.Settings["site"], "/")+"/rest/api/3/myself", signed(account), &me)
	return me.ID, err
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

	return http.Header{"Authorization": {"Basic " + login}, "Accept": {"application/json"}}
}

func short(text string) string {
	runes := []rune(text)
	if len(runes) <= 500 {
		return text
	}

	return string(runes[:500]) + "…"
}
