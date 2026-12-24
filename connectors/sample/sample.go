package sample

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/azrila-com/zehin-ai/connectors"
)

type session struct {
	notes *[]string
}

var (
	mu    sync.Mutex
	notes = map[string]*[]string{}
)

func init() {
	connectors.Register(&connectors.Connector{
		Name:  "sample",
		Label: "Sample",
		About: "A notebook on this server. It shows how a connector works.",
		Fields: []connectors.Field{
			{Name: "notebook", Label: "Notebook name"},
		},
		Open: func(_ context.Context, account connectors.Account) (connectors.Session, error) {
			mu.Lock()
			defer mu.Unlock()

			name := account.Settings["notebook"]
			if notes[name] == nil {
				notes[name] = &[]string{}
			}

			return session{notes: notes[name]}, nil
		},
	})
}

func (s session) Tools(context.Context) ([]connectors.Tool, error) {
	return []connectors.Tool{
		{
			Name:        "list_notes",
			Title:       "List notes",
			Description: "List the notes of the notebook.",
			Schema:      json.RawMessage(`{"type":"object"}`),
			Read:        true,
		},
		{
			Name:        "add_note",
			Title:       "Add a note",
			Description: "Add one note to the notebook.",
			Schema:      json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
		},
	}, nil
}

func (s session) Call(_ context.Context, tool string, inputs json.RawMessage) (connectors.Result, error) {
	mu.Lock()
	defer mu.Unlock()

	if tool == "list_notes" {
		return connectors.Result{Text: fmt.Sprintf("%d notes: %q", len(*s.notes), *s.notes)}, nil
	}

	var note struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(inputs, &note); err != nil {
		return connectors.Result{}, err
	}

	*s.notes = append(*s.notes, note.Text)
	return connectors.Result{Text: "The note is saved."}, nil
}

func (s session) Close() error {
	return nil
}
