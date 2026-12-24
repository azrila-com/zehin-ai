package sentry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/connectors/bridge"
)

const server = "https://mcp.sentry.dev/mcp?access=inspect,triage,seer"

var reading = regexp.MustCompile(`^(find_|get_|search_|render_|whoami$)`)

type delivery struct {
	Action string `json:"action"`

	Actor struct {
		Type string          `json:"type"`
		ID   json.RawMessage `json:"id"`
		Name string          `json:"name"`
	} `json:"actor"`

	Data struct {
		Issue *subject `json:"issue"`
		Error *subject `json:"error"`
		Event *subject `json:"event"`
	} `json:"data"`
}

type subject struct {
	Title string `json:"title"`
	Short string `json:"shortId"`
	URL   string `json:"web_url"`
}

func init() {
	connectors.Register(&connectors.Connector{
		Name:  "sentry",
		Label: "Sentry",
		About: "Issues, events, traces and releases of a Sentry organization.",
		Fields: []connectors.Field{{
			Name:   "token",
			Label:  "Personal token",
			Help:   "Create it in Sentry, Account Settings, Personal Tokens, with the scopes org:read, project:read, project:write, team:read, team:write and event:write.",
			Secret: true,
		}},
		Open:     open,
		Identify: identify,
		Describe: describe,
		Events: &connectors.Events{
			Help:   "In Sentry, open Organization Settings, Integrations, Custom Integrations and create an internal integration. Enter this address as the webhook URL and select the resources. Then paste the Client Secret of the integration here.",
			Given:  true,
			Kinds:  []string{"issue", "error", "event_alert", "comment", "metric_alert"},
			Verify: verify,
			Read:   read,
		},
	})
}

func open(ctx context.Context, account connectors.Account) (connectors.Session, error) {
	header := http.Header{"Authorization": {"Sentry-Bearer " + account.Settings["token"]}}

	return bridge.HTTP(ctx, server, header, func(tool *connectors.Tool) bool {
		tool.Read = reading.MatchString(tool.Name)
		return true
	})
}

func identify(ctx context.Context, account connectors.Account) (string, error) {
	var user struct {
		ID string `json:"id"`
	}

	header := http.Header{"Authorization": {"Bearer " + account.Settings["token"]}}
	err := connectors.Fetch(ctx, "https://sentry.io/api/0/users/me/", header, &user)

	return user.ID, err
}

func describe(tool string, inputs json.RawMessage) (where, content string) {
	return connectors.Pick(inputs, "issueId", "issueUrl", "projectSlug", "organizationSlug"), connectors.Pick(inputs, "note", "status", "assignedTo", "name")
}

func verify(secret string, header http.Header, body []byte) error {
	if !connectors.Signed(secret, body, header.Get("Sentry-Hook-Signature")) {
		return errors.New("the signature does not match")
	}

	return nil
}

func read(header http.Header, body []byte) (connectors.Event, error) {
	var sent delivery
	if err := json.Unmarshal(body, &sent); err != nil {
		return connectors.Event{}, err
	}

	kind := header.Get("Sentry-Hook-Resource")
	event := connectors.Event{ID: header.Get("Request-ID"), Kind: kind, Ignore: kind == "installation"}

	if sent.Actor.Type == "user" {
		json.Unmarshal(sent.Actor.ID, &event.Actor)
		if event.Actor == "" {
			event.Actor = string(sent.Actor.ID)
		}
	}

	event.Summary = fmt.Sprintf("%s %s by %s.", kind, sent.Action, sent.Actor.Name)
	for _, about := range []*subject{sent.Data.Issue, sent.Data.Error, sent.Data.Event} {
		if about != nil {
			event.Summary += fmt.Sprintf(" %s %s (%s).", about.Short, about.Title, about.URL)
		}
	}

	return event, nil
}
