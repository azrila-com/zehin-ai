package core

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
)

type saveDraftInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Thread *uuid.UUID `json:"thread,omitempty" doc:"Thread of the message box. Without it, the draft belongs to Chat."`
		Body   string     `json:"body" maxLength:"100000" doc:"Text of the message box. An empty text removes the draft."`
	}
}

type savedDraftOutput struct {
	Body struct {
		Revision int64 `json:"revision" doc:"Revision of the saved draft"`
	}
}

func (c *Core) registerDrafts(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "save-draft",
		Method:      http.MethodPut,
		Path:        "/api/projects/{project}/draft",
		Summary:     "Save the text that the owner wrote in a message box and did not send",
	}, c.saveDraft)
}

func (c *Core) saveDraft(ctx context.Context, in *saveDraftInput) (*savedDraftOutput, error) {
	draft := events.Draft{Project: in.Project, Thread: in.Body.Thread, Body: in.Body.Body}

	if _, err := c.project(ctx, draft.Project); err != nil {
		return nil, err
	}
	if draft.Thread != nil {
		if _, err := c.thread(ctx, draft.Project, *draft.Thread); err != nil {
			return nil, err
		}
	}

	revision, err := c.queries.SaveDraft(ctx, db.SaveDraftParams{ProjectID: draft.Project, ThreadID: draft.Thread, Body: draft.Body})
	if err != nil {
		return nil, err
	}

	draft.Revision = revision
	c.events.Publish(draft)

	saved := &savedDraftOutput{}
	saved.Body.Revision = revision

	return saved, nil
}

func (c *Core) draft(ctx context.Context, conv conversation) (events.Draft, error) {
	draft := events.Draft{Project: conv.project, Thread: conv.thread}

	row, err := c.queries.Draft(ctx, db.DraftParams{ProjectID: conv.project, ThreadID: conv.thread})
	if errors.Is(err, pgx.ErrNoRows) {
		return draft, nil
	}

	draft.Body, draft.Revision = row.Body, row.Revision
	return draft, err
}
