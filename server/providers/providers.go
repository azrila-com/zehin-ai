package providers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
)

type API struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	events  *events.Bus
	box     *box.Box
	folder  string
	signIns string
	image   string
}

type Model struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Efforts []string `json:"efforts" nullable:"false"`
}

type Window struct {
	Name     string     `json:"name" example:"5 hours"`
	Used     float64    `json:"used" doc:"Used part of the plan limit, in percent"`
	ResetsAt *time.Time `json:"resetsAt"`
}

type Provider struct {
	Name         string     `json:"name" enum:"claude,codex"`
	Label        string     `json:"label" example:"Claude Code"`
	Version      *string    `json:"version" doc:"Installed version. Null when the CLI is not installed."`
	SignedIn     bool       `json:"signedIn"`
	SignIn       string     `json:"signIn" enum:"none,subscription,key"`
	Usage        []Window   `json:"usage" nullable:"false" doc:"Plan usage that the provider reported in the last run"`
	UsageAt      *time.Time `json:"usageAt"`
	LimitedUntil *time.Time `json:"limitedUntil" doc:"Set while the provider is at its usage limit"`
	Models       []Model    `json:"models" nullable:"false"`
}

type providerName struct {
	Name string `path:"name" enum:"claude,codex"`
}

type secretInput struct {
	Name string `path:"name" enum:"claude,codex"`
	Body struct {
		Value string `json:"value" minLength:"1" maxLength:"4096"`
	}
}

type providerOutput struct {
	Body Provider
}

type providersOutput struct {
	Body []Provider `nullable:"false"`
}

type wizardInput struct {
	Body struct {
		Step string `json:"step" enum:"providers,combinations,connectors,notifications,project,done"`
	}
}

func New(pool *pgxpool.Pool, bus *events.Bus, containers *box.Box, data, image string) *API {
	return &API{
		pool:    pool,
		queries: db.New(pool),
		events:  bus,
		box:     containers,
		folder:  filepath.Join(data, "providers"),
		signIns: filepath.Join(data, "sign-in"),
		image:   image,
	}
}

func (a *API) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/providers/{name}/terminal", a.terminal)
}

func (a *API) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-providers",
		Method:      http.MethodGet,
		Path:        "/api/providers",
		Summary:     "List the providers with their install and sign-in state",
	}, a.list)

	huma.Register(api, huma.Operation{
		OperationID: "install-provider",
		Method:      http.MethodPost,
		Path:        "/api/providers/{name}/install",
		Summary:     "Install the newest version of the CLI, or update to it",
	}, a.install)

	huma.Register(api, huma.Operation{
		OperationID:   "set-provider-token",
		Method:        http.MethodPut,
		Path:          "/api/providers/{name}/token",
		Summary:       "Save the token that the subscription sign-in printed",
		DefaultStatus: http.StatusNoContent,
	}, a.setToken)

	huma.Register(api, huma.Operation{
		OperationID:   "set-provider-key",
		Method:        http.MethodPut,
		Path:          "/api/providers/{name}/key",
		Summary:       "Save an API key as the alternative to a subscription",
		DefaultStatus: http.StatusNoContent,
	}, a.setKey)

	huma.Register(api, huma.Operation{
		OperationID:   "sign-out-provider",
		Method:        http.MethodDelete,
		Path:          "/api/providers/{name}/sign-in",
		Summary:       "End the sign-in of a provider",
		DefaultStatus: http.StatusNoContent,
	}, a.signOut)

	huma.Register(api, huma.Operation{
		OperationID:   "set-wizard-step",
		Method:        http.MethodPut,
		Path:          "/api/wizard",
		Summary:       "Move the setup wizard to a step",
		DefaultStatus: http.StatusNoContent,
	}, a.setWizard)

	a.registerCombinations(api)
}

func (a *API) list(ctx context.Context, _ *struct{}) (*providersOutput, error) {
	providers := make([]Provider, len(order))

	for i, name := range order {
		state, err := a.state(ctx, clis[name])
		if err != nil {
			return nil, err
		}

		providers[i] = state
	}

	return &providersOutput{Body: providers}, nil
}

func (a *API) install(ctx context.Context, in *providerName) (*providerOutput, error) {
	cli := clis[in.Name]

	version, err := cli.latest(ctx)
	if err != nil {
		return nil, huma.Error502BadGateway("Zehin AI could not find the newest version of "+cli.Label+".", err)
	}

	folder := a.version(cli.Name, version)
	if !exists(folder, cli.binary) {
		if err := cli.download(ctx, version, folder); err != nil {
			os.RemoveAll(folder)
			return nil, huma.Error502BadGateway("Zehin AI could not download "+cli.Label+" "+version+".", err)
		}
	}

	if err := a.queries.SetProviderVersion(ctx, db.SetProviderVersionParams{Name: cli.Name, Version: &version}); err != nil {
		return nil, err
	}

	a.events.Changed("/api/providers")

	state, err := a.state(ctx, cli)
	return &providerOutput{Body: state}, err
}

func (a *API) setToken(ctx context.Context, in *secretInput) (*struct{}, error) {
	value := strings.TrimSpace(in.Body.Value)

	err := a.queries.SetProviderToken(ctx, db.SetProviderTokenParams{Name: in.Name, Token: &value})
	if err != nil {
		return nil, err
	}

	return nil, a.signedIn(ctx, clis[in.Name])
}

func (a *API) setKey(ctx context.Context, in *secretInput) (*struct{}, error) {
	value := strings.TrimSpace(in.Body.Value)

	err := a.queries.SetProviderAPIKey(ctx, db.SetProviderAPIKeyParams{Name: in.Name, ApiKey: &value})
	if err != nil {
		return nil, err
	}

	return nil, a.signedIn(ctx, clis[in.Name])
}

func (a *API) signOut(ctx context.Context, in *providerName) (*struct{}, error) {
	if err := a.queries.SignOutProvider(ctx, in.Name); err != nil {
		return nil, err
	}

	a.revoke(ctx, clis[in.Name])
	os.RemoveAll(a.Home(in.Name))

	a.events.Changed("/api/providers")
	return nil, nil
}

func (a *API) setWizard(ctx context.Context, in *wizardInput) (*struct{}, error) {
	if in.Body.Step != "providers" {
		ready, err := a.anySignedIn(ctx)
		if err != nil {
			return nil, err
		}
		if !ready {
			return nil, huma.Error409Conflict("Install one provider and sign in to it first.")
		}
	}

	if err := a.queries.SetWizard(ctx, in.Body.Step); err != nil {
		return nil, err
	}

	a.events.Changed("/api/session")
	return nil, nil
}

func (a *API) Home(name string) string {
	return filepath.Join(a.signIns, name)
}

func (a *API) Folder() string {
	return a.folder
}

func (a *API) SignIns() []box.Mount {
	var mounts []box.Mount

	for _, name := range order {
		if clis[name].hasSignIn(a.Home(name)) {
			mounts = append(mounts, box.Mount{Source: a.Home(name), Target: signInFolder + "/" + name})
		}
	}

	return mounts
}

func (a *API) version(name, version string) string {
	return filepath.Join(a.folder, name, version)
}

func (a *API) signedIn(ctx context.Context, cli *cli) error {
	_, err := a.queries.CreateCombination(ctx, db.CreateCombinationParams{
		Provider: cli.Name,
		Model:    cli.model,
		Effort:   cli.effort,
	})

	a.events.Changed("/api/providers")
	a.events.Changed("/api/combinations")
	return err
}

func (a *API) anySignedIn(ctx context.Context) (bool, error) {
	for _, name := range order {
		state, err := a.state(ctx, clis[name])
		if err != nil || state.SignedIn {
			return state.SignedIn, err
		}
	}

	return false, nil
}

func (a *API) state(ctx context.Context, cli *cli) (Provider, error) {
	row, err := a.queries.Provider(ctx, cli.Name)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Provider{}, err
	}

	provider := Provider{
		Name:         cli.Name,
		Label:        cli.Label,
		Version:      row.Version,
		SignIn:       "none",
		Usage:        []Window{},
		UsageAt:      row.UsageAt,
		LimitedUntil: row.LimitedUntil,
		Models:       cli.Models,
	}

	switch {
	case row.ApiKey != nil:
		provider.SignIn = "key"
	case row.Token != nil || cli.hasSignIn(a.Home(cli.Name)):
		provider.SignIn = "subscription"
	}

	provider.SignedIn = provider.Version != nil && provider.SignIn != "none"
	json.Unmarshal(row.Usage, &provider.Usage)

	return provider, nil
}
