package core

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/server/db"
)

type call struct {
	connector *connectors.Connector
	account   *uuid.UUID
	tool      string
	inputs    json.RawMessage
}

type Permission struct {
	Connector string    `json:"connector" doc:"Identifier that the permission belongs to"`
	Label     string    `json:"label" example:"Sample"`
	Tool      string    `json:"tool"`
	At        time.Time `json:"at"`
}

type accessOutput struct {
	Body []Permission `nullable:"false"`
}

type removeEntryInput struct {
	Project   uuid.UUID `path:"project"`
	Connector string    `query:"connector" required:"true"`
	Tool      string    `query:"tool" required:"true"`
}

var errWaits = errors.New(waits)

func (c *Core) registerAccess(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-access",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/access",
		Summary:     "List the saved permissions of a project",
	}, c.listAccess)

	huma.Register(api, huma.Operation{
		OperationID:   "remove-access",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}/access",
		Summary:       "Remove one saved permission. The next call of the tool asks again.",
		DefaultStatus: http.StatusNoContent,
	}, c.removeAccess)
}

func (c *Core) listAccess(ctx context.Context, in *projectID) (*accessOutput, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	rows, err := c.queries.Allowlist(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	accounts, err := c.queries.Accounts(ctx)
	if err != nil {
		return nil, err
	}

	entries := make([]Permission, len(rows))
	for i, row := range rows {
		entries[i] = Permission{Connector: row.Connector, Label: labelOf(row.Connector), Tool: row.Tool, At: row.CreatedAt}

		if row.Connector == environments {
			entries[i].Label = "Thread environments"
		}

		for _, account := range accounts {
			if account.ID.String() == row.Connector {
				entries[i].Label = account.Name
			}
		}
	}

	return &accessOutput{Body: entries}, nil
}

func (c *Core) removeAccess(ctx context.Context, in *removeEntryInput) (*struct{}, error) {
	removed, err := c.queries.Disallow(ctx, db.DisallowParams{ProjectID: in.Project, Connector: in.Connector, Tool: in.Tool})
	if err != nil {
		return nil, err
	}
	if removed == 0 {
		return nil, huma.Error404NotFound("This permission does not exist.")
	}

	c.events.Changed(path(in.Project, "/access"))
	return nil, nil
}

func (c *Core) operate(ctx context.Context, conv conversation, step *uuid.UUID, wanted call, granted bool) (*connectors.Result, error) {
	connector := wanted.connector

	accounts, err := c.selected(ctx, conv.project, connector, wanted.account)
	if err != nil {
		return nil, err
	}
	if len(accounts) == 0 {
		return nil, fmt.Errorf("this project does not use %s now. Tell the owner which connection the work needs", connector.Label)
	}

	resources, err := c.queries.ProjectResources(ctx, conv.project)
	if err != nil {
		return nil, err
	}

	var targets []string
	switch {
	case wanted.tool == publishTool:
		targets = []string{connectors.Pick(wanted.inputs, "repository")}

	case connector.Resource != nil:
		targets, err = connector.Resource.Targets(wanted.tool, wanted.inputs)
		if err != nil {
			return nil, err
		}
	}

	fitting := slices.DeleteFunc(slices.Clone(accounts), func(account db.Account) bool {
		return len(targets) == 0 || len(missing(resources, account.ID, targets)) > 0
	})
	if len(fitting) > 0 {
		accounts = fitting
	}

	tool, invoke, err := c.reach(ctx, conv, wanted, accounts[0])
	if err != nil {
		return nil, err
	}

	if len(accounts) > 1 {
		return nil, c.askAccount(ctx, conv, step, wanted, tool, accounts)
	}
	account := accounts[0]

	if absent := missing(resources, account.ID, targets); len(absent) > 0 {
		reason := "The call " + titleOf(tool) + " needs it."
		return nil, c.askResources(ctx, conv, step, connector, account, absent, reason)
	}

	if !tool.Read && !granted {
		allowed, err := c.queries.Allowed(ctx, db.AllowedParams{ProjectID: conv.project, Connector: keyOf(connector, account.ID), Tool: tool.Name})
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, c.askPermission(ctx, conv, step, wanted, tool, account)
		}
	}

	result, err := invoke()
	if err != nil {
		c.disconnect(account.ID)
		return nil, fmt.Errorf("the call to %s failed: %w", connector.Label, err)
	}

	return &result, nil
}

func (c *Core) reach(ctx context.Context, conv conversation, wanted call, account db.Account) (connectors.Tool, func() (connectors.Result, error), error) {
	if wanted.tool == publishTool && wanted.connector.Host != nil && conv.thread != nil {
		publish := connectors.Tool{Name: publishTool, Title: "Publish a branch"}

		return publish, func() (connectors.Result, error) { return c.publish(ctx, conv, account, wanted.inputs) }, nil
	}

	session, tools, err := c.connect(ctx, account)
	if err != nil {
		return connectors.Tool{}, nil, fmt.Errorf("Zehin AI could not connect to %s (%s): %w. Name this connection and the work that waits", wanted.connector.Label, account.Name, err)
	}

	index := slices.IndexFunc(tools, func(tool connectors.Tool) bool { return tool.Name == wanted.tool })
	if index < 0 {
		return connectors.Tool{}, nil, fmt.Errorf("%s does not offer the tool %s now", wanted.connector.Label, wanted.tool)
	}

	return tools[index], func() (connectors.Result, error) { return session.Call(ctx, wanted.tool, wanted.inputs) }, nil
}

func (c *Core) askPermission(ctx context.Context, conv conversation, step *uuid.UUID, wanted call, tool connectors.Tool, account db.Account) error {
	where, content := describe(wanted)

	payload := Payload{
		Connector:   wanted.connector.Label,
		ConnectorID: wanted.connector.Name,
		Account:     account.Name,
		AccountID:   &account.ID,
		Tool:        titleOf(tool),
		ToolID:      tool.Name,
		Content:     content,
		Inputs:      wanted.inputs,
	}

	return c.ask(ctx, conv, step, "tool", titleOf(tool)+" in "+where, payload)
}

func (c *Core) askAccount(ctx context.Context, conv conversation, step *uuid.UUID, wanted call, tool connectors.Tool, accounts []db.Account) error {
	where, content := describe(wanted)

	payload := Payload{
		Connector:   wanted.connector.Label,
		ConnectorID: wanted.connector.Name,
		Tool:        titleOf(tool),
		ToolID:      tool.Name,
		Content:     content,
		Inputs:      wanted.inputs,
	}
	for _, account := range accounts {
		payload.Accounts = append(payload.Accounts, Option{ID: account.ID.String(), Label: account.Name})
	}

	return c.ask(ctx, conv, step, "account", "Choose the account for "+titleOf(tool)+" in "+where, payload)
}

func (c *Core) ask(ctx context.Context, conv conversation, step *uuid.UUID, kind, title string, payload Payload) error {
	open, err := c.queries.OpenRequests(ctx, conv.project)
	if err != nil {
		return err
	}

	for _, request := range presentRequests(open) {
		same := request.Kind == kind && request.Payload.ToolID == payload.ToolID && bytes.Equal(request.Payload.Inputs, payload.Inputs)
		if same && sameThread(request.Thread, conv.thread) {
			return errWaits
		}
	}

	if _, err := c.open(ctx, conv, step, kind, title, payload); err != nil {
		return err
	}

	return errWaits
}

func (c *Core) askResources(ctx context.Context, conv conversation, step *uuid.UUID, connector *connectors.Connector, account db.Account, resources []string, reason string) error {
	parts := make([]Part, len(resources))
	for i, resource := range resources {
		parts[i] = Part{ID: account.ID.String() + "|" + resource, Label: resource, Account: account.Name, Reason: reason}
	}

	open, err := c.queries.OpenResourceRequests(ctx, conv.project)
	if err != nil {
		return err
	}

	for _, row := range open {
		if !sameThread(row.ThreadID, conv.thread) {
			continue
		}

		var payload Payload
		json.Unmarshal(row.Payload, &payload)

		for _, part := range parts {
			known := slices.ContainsFunc(payload.Parts, func(old Part) bool { return old.ID == part.ID })
			if !known {
				payload.Parts = append(payload.Parts, part)
			}
		}

		encoded, _ := json.Marshal(payload)
		if err := c.queries.SetRequestPayload(ctx, db.SetRequestPayloadParams{ID: row.ID, Payload: encoded}); err != nil {
			return err
		}

		c.changedRequests(conv.project)
		return errWaits
	}

	title := "Connect " + strings.ToLower(connector.Resource.Label) + " for this work"
	payload := Payload{Connector: connector.Label, ConnectorID: connector.Name, Reason: reason, Parts: parts}

	if _, err := c.open(ctx, conv, step, "resource", title, payload); err != nil {
		return err
	}

	return errWaits
}

func (c *Core) applyCall(ctx context.Context, row db.Request, request Request) error {
	conv := conversation{project: row.ProjectID, thread: row.ThreadID}
	payload := request.Payload
	name := fmt.Sprintf("%q in %s", payload.Tool, payload.Connector)

	connector, known := connectors.Find(payload.ConnectorID)
	if !known {
		return c.conclude(ctx, conv, row, "The connector is no longer on this server.", "The call "+name+" was not made. Its connector is no longer on this server.")
	}

	wanted := call{connector: connector, account: payload.AccountID, tool: payload.ToolID, inputs: payload.Inputs}
	granted := false

	switch {
	case request.Kind == "account":
		account, err := uuid.Parse(request.Decision.Choice)
		if err != nil {
			return err
		}
		wanted.account = &account

	case request.Decision.Choice == "deny":
		return c.conclude(ctx, conv, row, "", "The owner denied the call "+name+". The call was not made. Continue without it.")

	case request.Decision.Choice == "always":
		err := c.queries.Allow(ctx, db.AllowParams{ProjectID: row.ProjectID, Connector: keyOf(connector, *payload.AccountID), Tool: payload.ToolID})
		if err != nil {
			return err
		}

		c.events.Changed(path(row.ProjectID, "/access"))
		granted = true

	default:
		granted = true
	}

	result, err := c.operate(ctx, conv, row.StepID, wanted, granted)

	switch {
	case errors.Is(err, errWaits):
		return c.conclude(ctx, conv, row, "", "")
	case err != nil:
		return c.conclude(ctx, conv, row, "The call was not made: "+err.Error(), "The owner allowed the call "+name+", but it was not made: "+err.Error())
	case result.Failed:
		return c.conclude(ctx, conv, row, "The service reported an error: "+shorten(result.Text, 500), "The owner allowed the call "+name+". The service reported an error:\n"+result.Text)
	}

	return c.conclude(ctx, conv, row, "The service completed the operation.", "The owner allowed the call "+name+". The service answered:\n"+result.Text)
}

func (c *Core) conclude(ctx context.Context, conv conversation, row db.Request, outcome, notice string) error {
	if outcome != "" {
		if err := c.queries.SetRequestOutcome(ctx, db.SetRequestOutcomeParams{ID: row.ID, Outcome: &outcome}); err != nil {
			return err
		}
	}

	if notice != "" {
		c.tell(ctx, conv, notice)
	}

	return nil
}

func (c *Core) applyPart(ctx context.Context, row db.Request, id, choice string) error {
	conv := conversation{project: row.ProjectID, thread: row.ThreadID}

	account, resource, _ := strings.Cut(id, "|")
	if choice != "connect" {
		c.tell(ctx, conv, "The owner declined to connect "+resource+". Do not use it. Say in your report what you could not do.")
		return nil
	}

	accountID, err := uuid.Parse(account)
	if err != nil {
		return err
	}

	err = c.queries.SelectResource(ctx, db.SelectResourceParams{ProjectID: row.ProjectID, AccountID: accountID, Resource: resource, Label: resource})
	if err != nil {
		return err
	}

	c.tell(ctx, conv, "The owner connected "+resource+". Work that needs it can continue.")
	return nil
}

func (c *Core) connectResource(ctx context.Context, project uuid.UUID, selected Selected) error {
	err := c.queries.SelectResource(ctx, db.SelectResourceParams{
		ProjectID: project,
		AccountID: selected.Account,
		Resource:  selected.Resource,
		Label:     cmp.Or(selected.Label, selected.Resource),
	})
	if err != nil {
		return err
	}

	open, err := c.queries.OpenResourceRequests(ctx, project)
	if err != nil {
		return err
	}

	part := selected.Account.String() + "|" + selected.Resource
	for _, row := range open {
		if err := c.decidePart(ctx, row.ID, part, "connect"); err != nil && !errors.Is(err, errClosed) {
			return err
		}
	}

	c.changedRequests(project)
	return nil
}

func describe(wanted call) (where, content string) {
	if wanted.tool == publishTool {
		return connectors.Pick(wanted.inputs, "repository"), "The server sends the saved commits of the thread's branch to the code host."
	}

	if wanted.connector.Describe != nil {
		where, content = wanted.connector.Describe(wanted.tool, wanted.inputs)
	}

	if content == "" {
		content = spell(wanted.inputs)
	}

	return cmp.Or(where, wanted.connector.Label), content
}

func spell(inputs json.RawMessage) string {
	var fields map[string]any
	if json.Unmarshal(inputs, &fields) != nil {
		return string(inputs)
	}

	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	slices.Sort(names)

	var text strings.Builder
	for _, name := range names {
		if value, plain := fields[name].(string); plain {
			fmt.Fprintf(&text, "%s: %s\n", name, value)
			continue
		}

		value, _ := json.Marshal(fields[name])
		fmt.Fprintf(&text, "%s: %s\n", name, value)
	}

	return strings.TrimSpace(text.String())
}

func missing(selected []db.ProjectResource, account uuid.UUID, targets []string) []string {
	var absent []string

	for _, target := range targets {
		found := slices.ContainsFunc(selected, func(row db.ProjectResource) bool {
			return row.AccountID == account && strings.EqualFold(row.Resource, target)
		})
		if !found {
			absent = append(absent, target)
		}
	}

	return absent
}

func sameThread(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}
