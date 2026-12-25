package providers

import (
	"context"
	"slices"
)

type Choice struct {
	Provider string `json:"provider" enum:"claude,codex"`
	Model    string `json:"model" example:"claude-sonnet-5-6"`
	Effort   string `json:"effort" example:"medium"`
}

func (c Choice) Name() string {
	cli := clis[c.Provider]
	model, _ := cli.find(c.Model)

	return cli.Label + " · " + model.Name + " · " + label(c.Effort)
}

func (c Choice) Known() bool {
	cli, known := clis[c.Provider]
	if !known {
		return false
	}

	model, found := cli.find(c.Model)
	return found && slices.Contains(model.Efforts, c.Effort)
}

func (a *API) Ready(ctx context.Context) ([]Provider, error) {
	var ready []Provider

	for _, name := range order {
		state, err := a.state(ctx, clis[name])
		if err != nil {
			return nil, err
		}

		if state.SignedIn {
			ready = append(ready, state)
		}
	}

	return ready, nil
}
