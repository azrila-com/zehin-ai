package core

import (
	"context"
	"net/http"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/connectors"
)

const mentionLimit = 20

type mentionsInput struct {
	Project uuid.UUID `path:"project"`
	Search  string    `query:"search"`
}

type mentionsOutput struct {
	Body []Mention `nullable:"false"`
}

func (c *Core) registerMentions(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-mentions",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/mentions",
		Summary:     "List what the owner can point at with @ in a message",
	}, c.listMentions)
}

func (c *Core) listMentions(ctx context.Context, in *mentionsInput) (*mentionsOutput, error) {
	accounts, err := c.queries.ProjectAccounts(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	resources, err := c.queries.ProjectResources(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	threads, err := c.queries.Threads(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	files, err := c.queries.Files(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	var all []Mention
	listed := map[string]bool{}

	for _, account := range accounts {
		connector, known := connectors.Find(account.Connector)
		if !known {
			continue
		}

		mention := Mention{Kind: "connector", ID: connector.Name, Label: connector.Label}
		if connector.Separate {
			mention = Mention{Kind: "connector", ID: account.ID.String(), Label: account.Name}
		}

		if !listed[mention.ID] {
			listed[mention.ID] = true
			all = append(all, mention)
		}
	}

	for _, resource := range resources {
		all = append(all, Mention{Kind: "item", ID: resource.Resource, Label: resource.Label})
	}
	for _, row := range threads {
		all = append(all, Mention{Kind: "thread", ID: row.Thread.ID.String(), Label: row.Thread.Name})
	}
	for _, file := range files {
		kind := "file"
		if file.Folder {
			kind = "folder"
		}

		all = append(all, Mention{Kind: kind, ID: file.ID.String(), Label: file.Name})
	}

	search := strings.ToLower(in.Search)
	found := []Mention{}

	for _, mention := range all {
		if len(found) < mentionLimit && strings.Contains(strings.ToLower(mention.Label), search) {
			found = append(found, mention)
		}
	}

	return &mentionsOutput{Body: found}, nil
}
