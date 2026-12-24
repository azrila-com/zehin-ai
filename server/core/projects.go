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

type Project struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Coordinator uuid.UUID  `json:"coordinator" doc:"Saved combination for the coordinator"`
	Threads     *uuid.UUID `json:"threads" doc:"Saved combination for threads. Null lets the coordinator choose."`
	Goal        string     `json:"goal"`
	Archived    bool       `json:"archived"`
	CreatedAt   time.Time  `json:"createdAt"`

	Notifications Notifications `json:"notifications"`
}

type projectOutput struct {
	Body Project
}

type projectsOutput struct {
	Body []Project `nullable:"false"`
}

type createProjectInput struct {
	Body struct {
		Name        string     `json:"name" minLength:"1" maxLength:"80"`
		Coordinator uuid.UUID  `json:"coordinator"`
		Threads     *uuid.UUID `json:"threads" doc:"Null lets the coordinator choose a saved combination for each piece of work."`
	}
}

type renameProjectInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Name string `json:"name" minLength:"1" maxLength:"80"`
	}
}

type projectModelsInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Coordinator uuid.UUID  `json:"coordinator"`
		Threads     *uuid.UUID `json:"threads"`
	}
}

func (c *Core) registerProjects(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-projects",
		Method:      http.MethodGet,
		Path:        "/api/projects",
		Summary:     "List the projects",
	}, c.listProjects)

	huma.Register(api, huma.Operation{
		OperationID: "create-project",
		Method:      http.MethodPost,
		Path:        "/api/projects",
		Summary:     "Create a project with a name and the two role choices",
	}, c.createProject)

	huma.Register(api, huma.Operation{
		OperationID: "get-project",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}",
		Summary:     "Get one project",
	}, c.getProject)

	huma.Register(api, huma.Operation{
		OperationID:   "rename-project",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/name",
		Summary:       "Rename a project",
		DefaultStatus: http.StatusNoContent,
	}, c.renameProject)

	huma.Register(api, huma.Operation{
		OperationID:   "set-project-models",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/models",
		Summary:       "Choose the combination for the coordinator and the choice for threads",
		DefaultStatus: http.StatusNoContent,
	}, c.setProjectModels)
}

func (c *Core) listProjects(ctx context.Context, _ *struct{}) (*projectsOutput, error) {
	rows, err := c.queries.Projects(ctx)
	if err != nil {
		return nil, err
	}

	projects := make([]Project, len(rows))
	for i, row := range rows {
		projects[i] = presentProject(row)
	}

	return &projectsOutput{Body: projects}, nil
}

func (c *Core) createProject(ctx context.Context, in *createProjectInput) (*projectOutput, error) {
	if err := c.checkModels(ctx, in.Body.Coordinator, in.Body.Threads); err != nil {
		return nil, err
	}

	project, err := c.queries.CreateProject(ctx, db.CreateProjectParams{
		Name:                   strings.TrimSpace(in.Body.Name),
		CoordinatorCombination: in.Body.Coordinator,
		ThreadCombination:      in.Body.Threads,
	})
	if err != nil {
		return nil, err
	}

	c.tell(ctx, conversation{project: project.ID}, opening)
	c.events.Changed("/api/projects")

	return &projectOutput{Body: presentProject(project)}, nil
}

func (c *Core) getProject(ctx context.Context, in *projectID) (*projectOutput, error) {
	project, err := c.project(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	return &projectOutput{Body: presentProject(project)}, nil
}

func (c *Core) renameProject(ctx context.Context, in *renameProjectInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	err := c.queries.RenameProject(ctx, db.RenameProjectParams{ID: in.Project, Name: strings.TrimSpace(in.Body.Name)})
	if err != nil {
		return nil, err
	}

	c.events.Changed("/api/projects")
	return nil, nil
}

func (c *Core) setProjectModels(ctx context.Context, in *projectModelsInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}
	if err := c.checkModels(ctx, in.Body.Coordinator, in.Body.Threads); err != nil {
		return nil, err
	}

	err := c.queries.SetProjectModels(ctx, db.SetProjectModelsParams{
		ID:                     in.Project,
		CoordinatorCombination: in.Body.Coordinator,
		ThreadCombination:      in.Body.Threads,
	})
	if err != nil {
		return nil, err
	}

	c.events.Changed("/api/projects")
	return nil, nil
}

func (c *Core) checkModels(ctx context.Context, coordinator uuid.UUID, threads *uuid.UUID) error {
	if _, err := c.combination(ctx, coordinator); err != nil {
		return err
	}
	if threads == nil {
		return nil
	}

	_, err := c.combination(ctx, *threads)
	return err
}

func presentProject(row db.Project) Project {
	return Project{
		ID:          row.ID,
		Name:        row.Name,
		Coordinator: row.CoordinatorCombination,
		Threads:     row.ThreadCombination,
		Goal:        row.Goal,
		Archived:    row.ArchivedAt != nil,
		CreatedAt:   row.CreatedAt,

		Notifications: Notifications{Requests: row.NotifyRequests, Problems: row.NotifyProblems, Resolved: row.NotifyResolved},
	}
}
