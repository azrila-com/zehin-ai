package core

import (
	"context"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/server/db"
)

type Entry struct {
	ID   uuid.UUID `json:"id"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
}

type Knowledge struct {
	Goal         string  `json:"goal"`
	Instructions []Entry `json:"instructions" nullable:"false"`
	Memory       []Entry `json:"memory" nullable:"false"`
	Files        []File  `json:"files" nullable:"false"`
}

type knowledgeOutput struct {
	Body Knowledge
}

type textInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Body string `json:"body" maxLength:"20000"`
	}
}

type entryInput struct {
	Project uuid.UUID `path:"project"`
	Entry   uuid.UUID `path:"entry"`
	Body    struct {
		Body string `json:"body" minLength:"1" maxLength:"20000"`
	}
}

type entryID struct {
	Project uuid.UUID `path:"project"`
	Entry   uuid.UUID `path:"entry"`
}

func (c *Core) registerKnowledge(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-context",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/context",
		Summary:     "Get the goal, the instructions, the memory and the files of a project",
	}, c.getKnowledge)

	huma.Register(api, huma.Operation{
		OperationID:   "set-goal",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/goal",
		Summary:       "Edit the project goal",
		DefaultStatus: http.StatusNoContent,
	}, c.setGoal)

	huma.Register(api, huma.Operation{
		OperationID:   "edit-instruction",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/instructions/{entry}",
		Summary:       "Edit one project instruction",
		DefaultStatus: http.StatusNoContent,
	}, c.editInstruction)

	huma.Register(api, huma.Operation{
		OperationID:   "edit-memory",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/memory/{entry}",
		Summary:       "Edit one memory entry",
		DefaultStatus: http.StatusNoContent,
	}, c.editMemory)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-memory",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}/memory/{entry}",
		Summary:       "Delete one memory entry",
		DefaultStatus: http.StatusNoContent,
	}, c.deleteMemory)
}

func (c *Core) getKnowledge(ctx context.Context, in *projectID) (*knowledgeOutput, error) {
	project, err := c.project(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	instructions, err := c.queries.Instructions(ctx, project.ID)
	if err != nil {
		return nil, err
	}

	memories, err := c.queries.Memories(ctx, project.ID)
	if err != nil {
		return nil, err
	}

	files, err := c.queries.Files(ctx, project.ID)
	if err != nil {
		return nil, err
	}

	knowledge := Knowledge{
		Goal:         project.Goal,
		Instructions: make([]Entry, len(instructions)),
		Memory:       make([]Entry, len(memories)),
		Files:        presentFiles(files),
	}

	for i, row := range instructions {
		knowledge.Instructions[i] = Entry{ID: row.ID, Body: row.Body, At: row.CreatedAt}
	}
	for i, row := range memories {
		knowledge.Memory[i] = Entry{ID: row.ID, Body: row.Body, At: row.CreatedAt}
	}

	return &knowledgeOutput{Body: knowledge}, nil
}

func (c *Core) setGoal(ctx context.Context, in *textInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	err := c.queries.SetProjectGoal(ctx, db.SetProjectGoalParams{ID: in.Project, Goal: strings.TrimSpace(in.Body.Body)})
	if err != nil {
		return nil, err
	}

	c.events.Changed(path(in.Project, ""))
	return nil, nil
}

func (c *Core) editInstruction(ctx context.Context, in *entryInput) (*struct{}, error) {
	edited, err := c.queries.EditInstruction(ctx, db.EditInstructionParams{ProjectID: in.Project, ID: in.Entry, Body: in.Body.Body})

	return c.changedKnowledge(in.Project, edited, err)
}

func (c *Core) editMemory(ctx context.Context, in *entryInput) (*struct{}, error) {
	edited, err := c.queries.EditMemory(ctx, db.EditMemoryParams{ProjectID: in.Project, ID: in.Entry, Body: in.Body.Body})

	return c.changedKnowledge(in.Project, edited, err)
}

func (c *Core) deleteMemory(ctx context.Context, in *entryID) (*struct{}, error) {
	deleted, err := c.queries.DeleteMemory(ctx, db.DeleteMemoryParams{ProjectID: in.Project, ID: in.Entry})

	return c.changedKnowledge(in.Project, deleted, err)
}

func (c *Core) changedKnowledge(project uuid.UUID, rows int64, err error) (*struct{}, error) {
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, huma.Error404NotFound("This entry does not exist.")
	}

	c.events.Changed(path(project, "/context"))
	return nil, nil
}

func (c *Core) note(ctx context.Context, project uuid.UUID, kind, body string) error {
	if err := c.queries.AddNote(ctx, db.AddNoteParams{ProjectID: project, Kind: kind, Body: body}); err != nil {
		return err
	}

	c.events.Changed(path(project, ""))
	return nil
}
