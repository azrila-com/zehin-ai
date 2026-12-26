package core

import (
	"context"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/providers"
)

type Project struct {
	ID          uuid.UUID        `json:"id"`
	Name        string           `json:"name"`
	Coordinator providers.Choice `json:"coordinator" doc:"Model and effort level of the coordinator"`
	Threads     *ThreadChoice    `json:"threads" doc:"Model and effort level of threads. Null lets the coordinator choose."`
	Goal        string           `json:"goal"`
	Archived    bool             `json:"archived"`
	CreatedAt   time.Time        `json:"createdAt"`

	Look

	Notifications Notifications `json:"notifications"`
}

type Look struct {
	Icon  string `json:"icon" enum:"folder,code,terminal,bug,rocket,server,database,cloud,world,mobile,desktop,plug,robot,chart,cart,card,lock,book,flask,palette,gamepad,tool,bolt,star"`
	Color string `json:"color" enum:"gray,red,green,teal,blue,purple,pink"`
}

type ThreadChoice struct {
	_ struct{} `nullable:"true"`

	providers.Choice
}

type projectOutput struct {
	Body Project
}

type projectsOutput struct {
	Body []Project `nullable:"false"`
}

type createProjectInput struct {
	Body struct {
		Name        string           `json:"name" minLength:"1" maxLength:"80"`
		Coordinator providers.Choice `json:"coordinator"`
		Threads     *ThreadChoice    `json:"threads" doc:"Null lets the coordinator choose a model for each piece of work."`

		Look
	}
}

type renameProjectInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Name string `json:"name" minLength:"1" maxLength:"80"`
	}
}

type projectIconInput struct {
	Project uuid.UUID `path:"project"`
	Body    Look
}

type projectModelsInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Coordinator providers.Choice `json:"coordinator"`
		Threads     *ThreadChoice    `json:"threads"`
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
		OperationID:   "set-project-icon",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/icon",
		Summary:       "Choose the icon and the color of a project",
		DefaultStatus: http.StatusNoContent,
	}, c.setProjectIcon)

	huma.Register(api, huma.Operation{
		OperationID:   "set-project-models",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/models",
		Summary:       "Choose the model for the coordinator and the choice for threads",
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
	coordinator, threads := in.Body.Coordinator, in.Body.Threads.choice()
	if err := checkModels(coordinator, threads); err != nil {
		return nil, err
	}

	provider, model, effort := columns(threads)

	project, err := c.queries.CreateProject(ctx, db.CreateProjectParams{
		Name:                strings.TrimSpace(in.Body.Name),
		Icon:                in.Body.Icon,
		Color:               in.Body.Color,
		CoordinatorProvider: coordinator.Provider,
		CoordinatorModel:    coordinator.Model,
		CoordinatorEffort:   coordinator.Effort,
		ThreadProvider:      provider,
		ThreadModel:         model,
		ThreadEffort:        effort,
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

func (c *Core) setProjectIcon(ctx context.Context, in *projectIconInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	err := c.queries.SetProjectIcon(ctx, db.SetProjectIconParams{ID: in.Project, Icon: in.Body.Icon, Color: in.Body.Color})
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
	coordinator, threads := in.Body.Coordinator, in.Body.Threads.choice()
	if err := checkModels(coordinator, threads); err != nil {
		return nil, err
	}

	provider, model, effort := columns(threads)

	err := c.queries.SetProjectModels(ctx, db.SetProjectModelsParams{
		ID:                  in.Project,
		CoordinatorProvider: coordinator.Provider,
		CoordinatorModel:    coordinator.Model,
		CoordinatorEffort:   coordinator.Effort,
		ThreadProvider:      provider,
		ThreadModel:         model,
		ThreadEffort:        effort,
	})
	if err != nil {
		return nil, err
	}

	c.events.Changed("/api/projects")
	return nil, nil
}

func checkModels(coordinator providers.Choice, threads *providers.Choice) error {
	if !coordinator.Known() || threads != nil && !threads.Known() {
		return huma.Error422UnprocessableEntity("Choose a model and an effort level from the list.")
	}

	return nil
}

func (t *ThreadChoice) choice() *providers.Choice {
	if t == nil {
		return nil
	}

	return &t.Choice
}

func columns(choice *providers.Choice) (provider, model, effort *string) {
	if choice == nil {
		return nil, nil, nil
	}

	return &choice.Provider, &choice.Model, &choice.Effort
}

func choiceOf(provider, model, effort *string) *providers.Choice {
	if provider == nil {
		return nil
	}

	return &providers.Choice{Provider: *provider, Model: *model, Effort: *effort}
}

func coordinatorOf(row db.Project) providers.Choice {
	return providers.Choice{Provider: row.CoordinatorProvider, Model: row.CoordinatorModel, Effort: row.CoordinatorEffort}
}

func presentProject(row db.Project) Project {
	project := Project{
		ID:          row.ID,
		Name:        row.Name,
		Look:        Look{Icon: row.Icon, Color: row.Color},
		Coordinator: coordinatorOf(row),
		Goal:        row.Goal,
		Archived:    row.ArchivedAt != nil,
		CreatedAt:   row.CreatedAt,

		Notifications: Notifications{Requests: row.NotifyRequests, Problems: row.NotifyProblems, Resolved: row.NotifyResolved},
	}

	if threads := choiceOf(row.ThreadProvider, row.ThreadModel, row.ThreadEffort); threads != nil {
		project.Threads = &ThreadChoice{Choice: *threads}
	}

	return project
}
