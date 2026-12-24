package linear

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/connectors/bridge"
)

const (
	server  = "https://mcp.linear.app/mcp"
	graphql = "https://api.linear.app/graphql"
)

var reading = regexp.MustCompile(`(?i)^(list|get|search|retrieve|describe|read|view|query|check|extract|aggregate)`)

type delivery struct {
	Type   string `json:"type"`
	Action string `json:"action"`
	URL    string `json:"url"`
	SentAt int64  `json:"webhookTimestamp"`

	Actor *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"actor"`

	Data struct {
		Identifier string `json:"identifier"`
		Title      string `json:"title"`
		Body       string `json:"body"`
	} `json:"data"`
}

func init() {
	connectors.Register(&connectors.Connector{
		Name:  "linear",
		Label: "Linear",
		About: "Issues, projects, cycles and comments of a Linear workspace.",
		Fields: []connectors.Field{{
			Name:   "key",
			Label:  "API key",
			Help:   "Create it in Linear, Settings, Security and access, Personal API keys.",
			Secret: true,
		}},
		Open:     open,
		Identify: identify,
		Describe: describe,
		Events: &connectors.Events{
			Help:   "In Linear, open Settings, API, New webhook as a workspace admin. Enter this address and select the resource types. Then paste the signing secret of the webhook here.",
			Given:  true,
			Kinds:  []string{"Issue", "Comment", "Project", "Cycle", "IssueLabel"},
			Verify: verify,
			Read:   read,
		},
	})
}

func open(ctx context.Context, account connectors.Account) (connectors.Session, error) {
	header := http.Header{"Authorization": {"Bearer " + account.Settings["key"]}}

	return bridge.HTTP(ctx, server, header, func(tool *connectors.Tool) bool {
		tool.Read = reading.MatchString(tool.Name)
		return true
	})
}

func identify(ctx context.Context, account connectors.Account) (string, error) {
	query := bytes.NewBufferString(`{"query":"{ viewer { id } }"}`)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, graphql, query)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", account.Settings["key"])
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	var answer struct {
		Data struct {
			Viewer struct {
				ID string `json:"id"`
			} `json:"viewer"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		return "", err
	}
	if answer.Data.Viewer.ID == "" {
		return "", fmt.Errorf("Linear answered %s", response.Status)
	}

	return answer.Data.Viewer.ID, nil
}

func describe(tool string, inputs json.RawMessage) (where, content string) {
	return connectors.Pick(inputs, "id", "issueId", "issue", "identifier"), connectors.Pick(inputs, "body", "title", "description")
}

func verify(secret string, header http.Header, body []byte) error {
	if !connectors.Signed(secret, body, header.Get("Linear-Signature")) {
		return errors.New("the signature does not match")
	}

	var sent delivery
	if err := json.Unmarshal(body, &sent); err != nil {
		return err
	}

	if age := time.Since(time.UnixMilli(sent.SentAt)); age.Abs() > time.Minute {
		return errors.New("the delivery is older than one minute")
	}

	return nil
}

func read(header http.Header, body []byte) (connectors.Event, error) {
	var sent delivery
	if err := json.Unmarshal(body, &sent); err != nil {
		return connectors.Event{}, err
	}

	event := connectors.Event{ID: header.Get("Linear-Delivery"), Kind: sent.Type}
	event.Summary = fmt.Sprintf("%s %s: %s %s %s (%s).", sent.Type, sent.Action, sent.Data.Identifier, sent.Data.Title, sent.Data.Body, sent.URL)

	if sent.Actor != nil {
		event.Actor = sent.Actor.ID
		event.Summary += " By " + sent.Actor.Name + "."
	}

	return event, nil
}
