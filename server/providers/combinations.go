package providers

import (
	"context"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/server/db"
)

type Combination struct {
	ID       uuid.UUID `json:"id"`
	Provider string    `json:"provider" enum:"claude,codex"`
	Model    string    `json:"model"`
	Effort   string    `json:"effort"`
	Name     string    `json:"name" example:"Claude Code · Opus 5.6 · High"`
	AddedAt  time.Time `json:"addedAt"`
}

type combinationInput struct {
	Body struct {
		Provider string `json:"provider" enum:"claude,codex"`
		Model    string `json:"model"`
		Effort   string `json:"effort"`
	}
}

type combinationOutput struct {
	Body Combination
}

type combinationsOutput struct {
	Body []Combination `nullable:"false"`
}

type combinationID struct {
	ID uuid.UUID `path:"id"`
}

func (a *API) registerCombinations(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-combinations",
		Method:      http.MethodGet,
		Path:        "/api/combinations",
		Summary:     "List the saved model combinations",
	}, a.combinations)

	huma.Register(api, huma.Operation{
		OperationID: "save-combination",
		Method:      http.MethodPost,
		Path:        "/api/combinations",
		Summary:     "Save a provider, a model and an effort level as one combination",
	}, a.saveCombination)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-combination",
		Method:        http.MethodDelete,
		Path:          "/api/combinations/{id}",
		Summary:       "Delete a combination that no project uses",
		DefaultStatus: http.StatusNoContent,
	}, a.deleteCombination)
}

func (a *API) combinations(ctx context.Context, _ *struct{}) (*combinationsOutput, error) {
	rows, err := a.queries.Combinations(ctx)
	if err != nil {
		return nil, err
	}

	combinations := make([]Combination, len(rows))
	for i, row := range rows {
		combinations[i] = Present(row)
	}

	return &combinationsOutput{Body: combinations}, nil
}

func (a *API) saveCombination(ctx context.Context, in *combinationInput) (*combinationOutput, error) {
	cli, known := clis[in.Body.Provider]
	if !known {
		return nil, huma.Error422UnprocessableEntity("Zehin AI does not know this provider.")
	}

	state, err := a.state(ctx, cli)
	if err != nil {
		return nil, err
	}
	if !state.SignedIn {
		return nil, huma.Error409Conflict("Install " + cli.Label + " and sign in before you save a combination for it.")
	}

	model, found := cli.find(in.Body.Model)
	if !found || !slices.Contains(model.Efforts, in.Body.Effort) {
		return nil, huma.Error422UnprocessableEntity("Choose a model and an effort level from the list.")
	}

	row, err := a.queries.CreateCombination(ctx, db.CreateCombinationParams{
		Provider: cli.Name,
		Model:    model.ID,
		Effort:   in.Body.Effort,
	})
	if err != nil {
		return nil, err
	}

	a.events.Changed("/api/combinations")
	return &combinationOutput{Body: Present(row)}, nil
}

func (a *API) deleteCombination(ctx context.Context, in *combinationID) (*struct{}, error) {
	projects, err := a.queries.ProjectsWithCombination(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if len(projects) > 0 {
		return nil, huma.Error409Conflict("These projects use this combination: " + list(projects) + ". Choose another combination in each project first.")
	}

	if err := a.queries.DeleteCombination(ctx, in.ID); err != nil {
		return nil, err
	}

	a.events.Changed("/api/combinations")
	return nil, nil
}

func Present(row db.Combination) Combination {
	return Combination{
		ID:       row.ID,
		Provider: row.Provider,
		Model:    row.Model,
		Effort:   row.Effort,
		Name:     Name(row),
		AddedAt:  row.CreatedAt,
	}
}

func Name(row db.Combination) string {
	cli := clis[row.Provider]
	model, _ := cli.find(row.Model)

	return cli.Label + " · " + model.Name + " · " + label(row.Effort)
}
