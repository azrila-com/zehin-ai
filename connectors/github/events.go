package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/azrila-com/zehin-ai/connectors"
)

type delivery struct {
	Action string `json:"action"`
	Ref    string `json:"ref"`

	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`

	Repository struct {
		Name string `json:"full_name"`
	} `json:"repository"`

	PullRequest *subject `json:"pull_request"`
	Issue       *subject `json:"issue"`

	Comment *struct {
		Body string `json:"body"`
		URL  string `json:"html_url"`
	} `json:"comment"`

	Review *struct {
		State string `json:"state"`
		Body  string `json:"body"`
		URL   string `json:"html_url"`
	} `json:"review"`
}

type subject struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"html_url"`
}

var events = &connectors.Events{
	Help:  "In the repository on GitHub, open Settings, Webhooks, Add webhook. Enter this address and this secret, choose the content type application/json and select the events.",
	Kinds: []string{"pull_request", "pull_request_review", "issue_comment", "issues", "push", "workflow_run"},
	Verify: func(secret string, header http.Header, body []byte) error {
		signature, prefixed := strings.CutPrefix(header.Get("X-Hub-Signature-256"), "sha256=")
		if !prefixed || !connectors.Signed(secret, body, signature) {
			return errors.New("the signature does not match")
		}

		return nil
	},
	Read: func(header http.Header, body []byte) (connectors.Event, error) {
		var sent delivery
		if err := json.Unmarshal(body, &sent); err != nil {
			return connectors.Event{}, err
		}

		event := connectors.Event{
			ID:       header.Get("X-GitHub-Delivery"),
			Kind:     header.Get("X-GitHub-Event"),
			Actor:    sent.Sender.Login,
			Resource: sent.Repository.Name,
			Ignore:   header.Get("X-GitHub-Event") == "ping",
		}

		event.Summary = strings.TrimSpace(fmt.Sprintf("%s %s in %s by %s. %s", event.Kind, sent.Action, sent.Repository.Name, sent.Sender.Login, details(sent)))
		return event, nil
	},
}

func details(sent delivery) string {
	var text strings.Builder

	for _, about := range []*subject{sent.PullRequest, sent.Issue} {
		if about != nil {
			fmt.Fprintf(&text, "#%d %s (%s). ", about.Number, about.Title, about.URL)
		}
	}

	if sent.Review != nil {
		fmt.Fprintf(&text, "Review %s: %s (%s). ", sent.Review.State, short(sent.Review.Body), sent.Review.URL)
	}
	if sent.Comment != nil {
		fmt.Fprintf(&text, "Comment: %s (%s). ", short(sent.Comment.Body), sent.Comment.URL)
	}
	if sent.Ref != "" {
		fmt.Fprintf(&text, "Ref %s. ", sent.Ref)
	}

	return text.String()
}

func short(text string) string {
	runes := []rune(text)
	if len(runes) <= 500 {
		return text
	}

	return string(runes[:500]) + "…"
}
