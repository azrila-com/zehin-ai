package connectors

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"uuid"
)

type Connector struct {
	Name  string
	Label string
	About string

	Fields []Field

	Separate bool

	Open func(ctx context.Context, account Account) (Session, error)

	Identify func(ctx context.Context, account Account) (string, error)

	Describe func(tool string, inputs json.RawMessage) (where, content string)

	Resource *Resource
	Events   *Events
	Host     *Host

	Items func(ctx context.Context, account Account, search string) ([]Item, error)
}

type Field struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Help     string `json:"help"`
	Guide    string `json:"guide" doc:"Address of a page of the service that explains how to get the value. Empty when the connector names none."`
	Lines    bool   `json:"lines" doc:"True when the value has one entry on each line"`
	Secret   bool   `json:"secret" doc:"True when the value is never displayed again"`
	Optional bool   `json:"optional"`
}

type Account struct {
	ID       uuid.UUID
	Name     string
	Settings map[string]string
}

type Session interface {
	Tools(ctx context.Context) ([]Tool, error)
	Call(ctx context.Context, tool string, inputs json.RawMessage) (Result, error)
	Close() error
}

type Tool struct {
	Name        string
	Title       string
	Description string
	Schema      json.RawMessage

	Read bool
}

type Result struct {
	Text   string
	Images []Image
	Failed bool
}

type Image struct {
	Data      []byte
	MediaType string
}

type Item struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Resource struct {
	Label string
	One   string

	List func(ctx context.Context, account Account, search string) ([]Item, error)

	Targets func(tool string, inputs json.RawMessage) ([]string, error)
}

type Events struct {
	Help  string
	Given bool
	Kinds []string

	Verify func(secret string, header http.Header, body []byte) error

	Read func(header http.Header, body []byte) (Event, error)
}

type Event struct {
	ID       string
	Kind     string
	Actor    string
	Resource string
	Summary  string
	Ignore   bool
}

type Host struct {
	Remote func(account Account, resource string) (address string, header string)
}

var registry = map[string]*Connector{}

func Register(connector *Connector) {
	registry[connector.Name] = connector
}

func Find(name string) (*Connector, bool) {
	connector, known := registry[name]
	return connector, known
}

func All() []*Connector {
	all := make([]*Connector, 0, len(registry))
	for _, connector := range registry {
		all = append(all, connector)
	}

	slices.SortFunc(all, func(a, b *Connector) int { return cmp.Compare(a.Label, b.Label) })

	return all
}

func Fetch(ctx context.Context, address string, header http.Header, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header = header

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", request.URL.Host, response.Status)
	}

	return json.NewDecoder(response.Body).Decode(target)
}

func Pick(inputs json.RawMessage, names ...string) string {
	var fields map[string]any
	json.Unmarshal(inputs, &fields)

	for _, name := range names {
		switch value := fields[name].(type) {
		case string:
			if value != "" {
				return value
			}
		case float64:
			return strconv.FormatFloat(value, 'f', -1, 64)
		}
	}

	return ""
}

func Signed(secret string, body []byte, signature string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(strings.ToLower(signature)))
}
