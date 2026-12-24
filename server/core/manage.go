package core

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/server/db"
)

type deleteProjectInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Name string `json:"name" doc:"The current name of the project, entered by the owner"`
	}
}

func (c *Core) registerManage(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "archive-project",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/archive",
		Summary:       "Archive a project. The running step finishes and no further work starts.",
		DefaultStatus: http.StatusNoContent,
	}, c.archiveProject)

	huma.Register(api, huma.Operation{
		OperationID:   "restore-project",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/restore",
		Summary:       "Restore an archived project. The coordinator checks the requests that were open.",
		DefaultStatus: http.StatusNoContent,
	}, c.restoreProject)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-project",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}",
		Summary:       "Delete a project for good with its threads, tasks, requests, files and environments",
		DefaultStatus: http.StatusNoContent,
	}, c.deleteProject)
}

func (c *Core) archiveProject(ctx context.Context, in *projectID) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	if err := c.queries.ArchiveProject(ctx, in.Project); err != nil {
		return nil, err
	}
	if err := c.queries.PauseProjectTasks(ctx, in.Project); err != nil {
		return nil, err
	}
	if err := c.queries.HoldRequests(ctx, in.Project); err != nil {
		return nil, err
	}

	c.changedRequests(in.Project)
	return nil, nil
}

func (c *Core) restoreProject(ctx context.Context, in *projectID) (*struct{}, error) {
	project, err := c.project(ctx, in.Project)
	if err != nil {
		return nil, err
	}
	if project.ArchivedAt == nil {
		return nil, nil
	}

	held, err := c.queries.HeldRequests(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	if err := c.queries.RestoreProject(ctx, in.Project); err != nil {
		return nil, err
	}

	conv := conversation{project: in.Project}
	notice := "The owner restored this project from the archive. Every task is paused and every thread is idle. Start no other work."

	if len(held) > 0 {
		c.note(ctx, in.Project, "status", "Restoring. Checking "+count(len(held), "open request")+".")

		notice += " These requests were open when the project was archived:\n"
		for _, request := range held {
			notice += fmt.Sprintf("- (id %s) %s\n", request.ID, request.Title)
		}
		notice += "Check each one with read tools only. Call return_request for a request that is still needed. Call close_request with the reason for a request that is no longer needed. Leave a request that you could not check. The server returns it marked Not checked. Then report the result in Chat."
	}

	c.tell(ctx, conv, notice)
	c.changedRequests(in.Project)

	return nil, nil
}

func (c *Core) deleteProject(ctx context.Context, in *deleteProjectInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	running, err := c.queries.ProjectRunningSteps(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	deleted, err := c.queries.DeleteProject(ctx, db.DeleteProjectParams{ID: in.Project, Name: in.Body.Name})
	if err != nil {
		return nil, err
	}
	if deleted == 0 {
		return nil, huma.Error422UnprocessableEntity("Enter the current name of the project to delete it.")
	}

	for _, step := range running {
		if live, found := c.live.Load(step.ID); found {
			live.(*run).halt(ctx)
		}
	}

	c.discard(ctx, in.Project)
	os.RemoveAll(filepath.Join(c.config.Data, "projects", in.Project.String()))

	c.events.Changed("/api/projects")
	c.events.Changed("/api/inbox")

	return nil, nil
}

func (c *Core) finishRestore(ctx context.Context, project uuid.UUID) {
	returned, _ := c.queries.ReturnHeldRequests(ctx, project)
	c.queries.SetRestored(ctx, project)

	if returned > 0 {
		c.leave(ctx, conversation{project: project}, count(int(returned), "request")+" returned marked Not checked, because the check did not finish.")
	}

	c.changedRequests(project)
}

func count(number int, thing string) string {
	if number == 1 {
		return "1 " + thing
	}

	return fmt.Sprintf("%d %ss", number, thing)
}
