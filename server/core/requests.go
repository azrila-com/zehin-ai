package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/db"
)

const undoWindow = 5 * time.Second

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Part struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Account string `json:"account,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Choice  string `json:"choice,omitempty" enum:"connect,decline"`
}

type Payload struct {
	Connector string          `json:"connector,omitempty" doc:"Name of the connector"`
	Account   string          `json:"account,omitempty" doc:"Name of the account that does the work"`
	Tool      string          `json:"tool,omitempty" doc:"Plain name of the tool"`
	Content   string          `json:"content,omitempty" doc:"The real content of the call, taken from its inputs"`
	Inputs    json.RawMessage `json:"inputs,omitempty" doc:"Raw inputs of the call"`
	Accounts  []Option        `json:"accounts,omitempty"`
	Parts     []Part          `json:"parts,omitempty"`
	Question  string          `json:"question,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Error     string          `json:"error,omitempty"`
	Provider  string          `json:"provider,omitempty"`
	Interval  string          `json:"interval,omitempty"`

	ConnectorID string     `json:"connectorId,omitempty"`
	AccountID   *uuid.UUID `json:"accountId,omitempty"`
	ToolID      string     `json:"toolId,omitempty"`
	TaskID      *uuid.UUID `json:"taskId,omitempty"`
}

type Decision struct {
	_ struct{} `nullable:"true"`

	Choice string `json:"choice" doc:"once, always, deny, accept, decline, retry, stop, answer or the identifier of an account"`
	Answer string `json:"answer,omitempty"`
}

type Request struct {
	ID        uuid.UUID  `json:"id"`
	Seq       int64      `json:"seq"`
	Project   uuid.UUID  `json:"project"`
	Thread    *uuid.UUID `json:"thread"`
	Kind      string     `json:"kind" enum:"tool,account,resource,environment,interval,failure,sign-in,question"`
	Title     string     `json:"title" doc:"What will happen and where, in plain words"`
	Payload   Payload    `json:"payload"`
	State     string     `json:"state" enum:"open,chosen,settled,closed,held" doc:"A held request waits for the check after Restore"`
	Decision  *Decision  `json:"decision"`
	Outcome   *string    `json:"outcome" doc:"What the service said after the decision, or why the request was closed"`
	Unchecked bool       `json:"unchecked" doc:"True when a restored request could not be checked"`
	ActsAt    *time.Time `json:"actsAt" doc:"The server acts on the choice at this time. Undo works before it."`
	At        time.Time  `json:"at"`
}

type requestsOutput struct {
	Body []Request `nullable:"false"`
}

type requestID struct {
	Request uuid.UUID `path:"request"`
}

type decideInput struct {
	Request uuid.UUID `path:"request"`
	Body    struct {
		Choice string `json:"choice" minLength:"1"`
		Answer string `json:"answer,omitempty" maxLength:"20000"`
		Part   string `json:"part,omitempty" doc:"Part of a request with several parts"`
	}
}

var errClosed = huma.Error409Conflict("This request is already settled. Nothing was run and nothing was saved.")

func (c *Core) registerRequests(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-inbox",
		Method:      http.MethodGet,
		Path:        "/api/inbox",
		Summary:     "List the open requests of all projects",
	}, c.inbox)

	huma.Register(api, huma.Operation{
		OperationID:   "decide-request",
		Method:        http.MethodPost,
		Path:          "/api/requests/{request}/decision",
		Summary:       "Answer a request. The first accepted answer settles it on every client.",
		DefaultStatus: http.StatusNoContent,
	}, c.decide)

	huma.Register(api, huma.Operation{
		OperationID:   "undo-decision",
		Method:        http.MethodDelete,
		Path:          "/api/requests/{request}/decision",
		Summary:       "Take back a choice before the server acts on it",
		DefaultStatus: http.StatusNoContent,
	}, c.undo)
}

func (c *Core) inbox(ctx context.Context, _ *struct{}) (*requestsOutput, error) {
	rows, err := c.queries.Inbox(ctx)
	if err != nil {
		return nil, err
	}

	return &requestsOutput{Body: presentRequests(rows)}, nil
}

func (c *Core) decide(ctx context.Context, in *decideInput) (*struct{}, error) {
	request, err := c.queries.Request(ctx, in.Request)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("This request does not exist.")
	}
	if err != nil {
		return nil, err
	}

	if request.Kind == "resource" {
		err := c.decidePart(ctx, request.ID, in.Body.Part, in.Body.Choice)
		c.changedRequests(request.ProjectID)

		return nil, err
	}

	decision, _ := json.Marshal(Decision{Choice: in.Body.Choice, Answer: in.Body.Answer})

	chosen, err := c.queries.ChooseRequest(ctx, db.ChooseRequestParams{ID: request.ID, Decision: decision})
	if err != nil {
		return nil, err
	}
	if chosen == 0 {
		return nil, errClosed
	}

	time.AfterFunc(undoWindow, func() { c.settle(request.ID) })

	c.changedRequests(request.ProjectID)
	return nil, nil
}

func (c *Core) undo(ctx context.Context, in *requestID) (*struct{}, error) {
	request, err := c.queries.Request(ctx, in.Request)
	if err != nil {
		return nil, huma.Error404NotFound("This request does not exist.")
	}

	undone, err := c.queries.UndoRequest(ctx, request.ID)
	if err != nil {
		return nil, err
	}
	if undone == 0 {
		return nil, huma.Error409Conflict("The server already acted on this choice.")
	}

	c.changedRequests(request.ProjectID)
	return nil, nil
}

func (c *Core) settle(id uuid.UUID) {
	ctx := context.Background()

	request, err := c.queries.SettleRequest(ctx, id)
	if err != nil {
		return
	}

	if err := c.apply(ctx, request); err != nil {
		slog.Error("request decision failed", "request", id, "error", err)
	}

	c.changedRequests(request.ProjectID)
}

func (c *Core) apply(ctx context.Context, row db.Request) error {
	request := presentRequest(row)
	conv := conversation{project: row.ProjectID, thread: row.ThreadID}

	switch request.Kind {
	case "question":
		c.tell(ctx, conv, fmt.Sprintf("The owner answered your question %q:\n%s", request.Payload.Question, request.Decision.Answer))

	case "failure":
		if request.Decision.Choice == "retry" {
			c.wake(conv)
			return nil
		}

		return c.drop(ctx, conv, row.StepID)

	case "sign-in":
		return c.wakeAll(ctx)

	case "tool", "account":
		return c.applyCall(ctx, row, request)

	case "interval":
		return c.applyInterval(ctx, row, request)

	case "environment":
		return c.applyEnvironment(ctx, row, request)
	}

	return nil
}

func (c *Core) drop(ctx context.Context, conv conversation, step *uuid.UUID) error {
	if err := c.queries.ReadMessages(ctx, db.ReadMessagesParams{ProjectID: conv.project, ThreadID: conv.thread, StepID: step}); err != nil {
		return err
	}

	err := c.queries.ReadNotices(ctx, db.ReadNoticesParams{ProjectID: conv.project, ThreadID: conv.thread, StepID: step})

	c.changed(conv)
	return err
}

func (c *Core) decidePart(ctx context.Context, id uuid.UUID, part, choice string) error {
	var decided db.Request

	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		queries := c.queries.WithTx(tx)

		row, err := queries.LockRequest(ctx, id)
		if err != nil {
			return err
		}
		if row.State != "open" {
			return errClosed
		}

		var payload Payload
		json.Unmarshal(row.Payload, &payload)

		state, found := "settled", false
		for i := range payload.Parts {
			if payload.Parts[i].ID == part && payload.Parts[i].Choice == "" {
				payload.Parts[i].Choice = choice
				found = true
			}
			if payload.Parts[i].Choice == "" {
				state = "open"
			}
		}
		if !found {
			return errClosed
		}

		row.Payload, _ = json.Marshal(payload)
		row.State = state
		decided = row

		return queries.SettlePartRequest(ctx, db.SettlePartRequestParams{ID: id, Payload: row.Payload, State: state})
	})
	if err != nil {
		return err
	}

	return c.applyPart(ctx, decided, part, choice)
}

func (c *Core) settleChosen(ctx context.Context) error {
	chosen, err := c.queries.ChosenRequests(ctx)
	if err != nil {
		return err
	}

	for _, request := range chosen {
		time.AfterFunc(time.Until(*request.ActsAt), func() { c.settle(request.ID) })
	}

	return nil
}

func (c *Core) open(ctx context.Context, conv conversation, step *uuid.UUID, kind, title string, payload Payload) (db.Request, error) {
	encoded, _ := json.Marshal(payload)

	request, err := c.queries.OpenRequest(ctx, db.OpenRequestParams{
		ProjectID: conv.project,
		ThreadID:  conv.thread,
		StepID:    step,
		Kind:      kind,
		Title:     title,
		Payload:   encoded,
	})
	if err != nil {
		return request, err
	}

	event := "request"
	if kind == "failure" || kind == "sign-in" {
		event = "problem"
	}

	c.changedRequests(conv.project)
	c.notify(ctx, conv.project, event, title, linkTo(conv))

	return request, nil
}

func (c *Core) closeRequest(ctx context.Context, id uuid.UUID, reason string) (bool, error) {
	request, err := c.queries.Request(ctx, id)
	if err != nil {
		return false, err
	}

	closed, err := c.queries.CloseRequest(ctx, db.CloseRequestParams{ID: id, Outcome: &reason})
	if err != nil || closed == 0 {
		return false, err
	}

	if proposed := presentRequest(request).Payload.TaskID; proposed != nil {
		c.queries.DeleteUnapprovedTask(ctx, *proposed)
	}

	c.changedRequests(request.ProjectID)
	return true, nil
}

func (c *Core) changedRequests(project uuid.UUID) {
	c.events.Changed(path(project, ""))
	c.events.Changed("/api/inbox")
	c.events.Changed("/api/projects")
}

func presentRequests(rows []db.Request) []Request {
	requests := make([]Request, len(rows))
	for i, row := range rows {
		requests[i] = presentRequest(row)
	}

	return requests
}

func presentRequest(row db.Request) Request {
	request := Request{
		ID:        row.ID,
		Seq:       row.Seq,
		Project:   row.ProjectID,
		Thread:    row.ThreadID,
		Kind:      row.Kind,
		Title:     row.Title,
		State:     row.State,
		Outcome:   row.Outcome,
		Unchecked: row.Unchecked,
		ActsAt:    row.ActsAt,
		At:        row.CreatedAt,
	}

	json.Unmarshal(row.Payload, &request.Payload)
	if row.Decision != nil {
		json.Unmarshal(row.Decision, &request.Decision)
	}

	return request
}
