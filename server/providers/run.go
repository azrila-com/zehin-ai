package providers

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
)

type Launch struct {
	Model   string
	Effort  string
	Session string
	Resume  bool
	System  string
	Gateway string
	Token   string
	Shell   bool
}

type Command struct {
	Args []string
	Env  []string
}

const (
	Folder       = "/opt/zehin/providers"
	signInFolder = "/opt/zehin/sign-in"
	runUser      = "1000:1000"
)

type Event struct {
	Text    string
	Reset   bool
	Tool    *Call
	Session string
	Usage   []Window
	Limited bool
	Limit   *time.Time
	Done    *Outcome
}

type Call struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Input  json.RawMessage `json:"input,omitempty"`
	Output string          `json:"output,omitempty"`
}

type Outcome struct {
	Text  string
	Error string
	Kind  string
}

const (
	Failed      = "failed"
	SignedOut   = "signed-out"
	Limited     = "limited"
	Interrupted = "interrupted"
)

type Runner struct {
	Name    string
	Label   string
	Binary  string
	Domains []string
	Mounts  []box.Mount
	Prepare func(state string, launch Launch) error
	Command func(Launch) Command
	Parse   func(line []byte) []Event
	Kind    func(problem string) string
	After   func(state, session string) []Event
}

var ErrNotReady = errors.New("the provider is not installed or not signed in")

func (a *API) Runner(ctx context.Context, name string) (Runner, *time.Time, error) {
	cli := clis[name]

	row, err := a.queries.Provider(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.Version == nil) {
		return Runner{}, nil, ErrNotReady
	}
	if err != nil {
		return Runner{}, nil, err
	}

	secrets := cli.secrets(row)
	shared := cli.hasSignIn(a.Home(name))

	if len(secrets) == 0 && !shared {
		return Runner{}, nil, ErrNotReady
	}

	runner := Runner{
		Name:    cli.Name,
		Label:   cli.Label,
		Binary:  filepath.Join(Folder, name, *row.Version, cli.binary),
		Domains: cli.domains,
		Mounts:  []box.Mount{{Source: a.version(name, *row.Version), Target: filepath.Join(Folder, name, *row.Version), ReadOnly: true}},
		Parse:   cli.parse,
		Kind:    cli.kind,
		After:   cli.after,
		Prepare: func(state string, launch Launch) error {
			if cli.prepare == nil {
				return nil
			}

			return cli.prepare(state, launch, shared)
		},
		Command: func(launch Launch) Command {
			command := cli.command(launch)
			command.Env = append(command.Env, secrets...)

			return command
		},
	}

	if shared {
		runner.Mounts = append(runner.Mounts, box.Mount{Source: a.Home(name), Target: signInFolder + "/" + name})
	}

	return runner, row.LimitedUntil, nil
}

func (a *API) Report(ctx context.Context, name string, event Event) {
	if len(event.Usage) == 0 && !event.Limited {
		return
	}

	if len(event.Usage) > 0 {
		a.saveUsage(ctx, name, event.Usage)
	}

	if event.Limited {
		a.limit(ctx, name, event.Limit)
	}

	a.events.Changed("/api/providers")
}

func (a *API) limit(ctx context.Context, name string, until *time.Time) {
	if until == nil {
		row, _ := a.queries.Provider(ctx, name)
		if row.LimitedUntil != nil && row.LimitedUntil.After(time.Now()) {
			return
		}

		retry := time.Now().Add(15 * time.Minute)
		until = &retry
	}

	a.queries.SetProviderLimit(ctx, db.SetProviderLimitParams{Name: name, LimitedUntil: until})
}

func (a *API) saveUsage(ctx context.Context, name string, fresh []Window) {
	row, _ := a.queries.Provider(ctx, name)

	var windows []Window
	json.Unmarshal(row.Usage, &windows)

	for _, window := range fresh {
		kept := windows[:0]
		for _, old := range windows {
			if old.Name != window.Name {
				kept = append(kept, old)
			}
		}

		windows = append(kept, window)
	}

	usage, _ := json.Marshal(windows)
	a.queries.SetProviderUsage(ctx, db.SetProviderUsageParams{Name: name, Usage: usage})
}

func (a *API) ClearLimit(ctx context.Context, name string) {
	a.queries.SetProviderLimit(ctx, db.SetProviderLimitParams{Name: name})
	a.events.Changed("/api/providers")
}

func (a *API) Label(name string) string {
	return clis[name].Label
}

func Domains() []string {
	var domains []string
	for _, name := range order {
		domains = append(domains, clis[name].domains...)
	}

	return domains
}
