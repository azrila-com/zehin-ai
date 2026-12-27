package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
	"github.com/azrila-com/zehin-ai/server/providers"
)

type Thread struct {
	ID           uuid.UUID  `json:"id"`
	Seq          int64      `json:"seq"`
	Project      uuid.UUID  `json:"project"`
	Name         string     `json:"name"`
	Assignment   string     `json:"assignment"`
	Status       string     `json:"status" enum:"waiting-on-you,working,waiting-on-others,idle,resolved"`
	WaitingOn    *string    `json:"waitingOn" doc:"What the thread waits for when its status is waiting-on-others"`
	WaitingUntil *time.Time `json:"waitingUntil" doc:"Time at which work continues by itself"`
	Environment  bool       `json:"environment"`
	Branch       string     `json:"branch" doc:"Branch of a code thread. Empty for other threads."`
	At           time.Time  `json:"at"`
}

type Step struct {
	ID        uuid.UUID   `json:"id"`
	Seq       int64       `json:"seq"`
	Thread    *uuid.UUID  `json:"thread"`
	State     string      `json:"state" enum:"running,done,stopped,failed,limited"`
	Summary   string      `json:"summary" doc:"What the step did with its tools, in plain words. Empty when it used none or only tools for threads."`
	Threads   []uuid.UUID `json:"threads" nullable:"false" doc:"Threads that the step is about. It read their reports or named them in a tool call."`
	Provider  string      `json:"provider" enum:"claude,codex"`
	Model     string      `json:"model" example:"Claude Code · Opus 5.6 · High"`
	Output    string      `json:"output" doc:"Text of the step. A list has it only for a running step."`
	Error     *string     `json:"error"`
	StartedAt time.Time   `json:"startedAt"`
	EndedAt   *time.Time  `json:"endedAt"`
}

type StepDetails struct {
	Step
	Calls []providers.Call `json:"calls" nullable:"false" doc:"Tool calls of the step with their inputs and outputs"`
}

type ThreadView struct {
	Thread   Thread    `json:"thread"`
	Code     []Code    `json:"code" nullable:"false" doc:"Repositories of a code thread"`
	Running  bool      `json:"running" doc:"True while the environment of the thread runs"`
	Messages []Message `json:"messages" nullable:"false"`
	Steps    []Step    `json:"steps" nullable:"false"`
	Requests []Request `json:"requests" nullable:"false"`

	Draft events.Draft `json:"draft" doc:"Unsent text of the message box"`
}

type threadsOutput struct {
	Body []Thread `nullable:"false"`
}

type threadOutput struct {
	Body ThreadView
}

type stepOutput struct {
	Body StepDetails
}

type threadID struct {
	Project uuid.UUID `path:"project"`
	Thread  uuid.UUID `path:"thread"`
}

type stepID struct {
	Project uuid.UUID `path:"project"`
	Step    uuid.UUID `path:"step"`
}

var errNotRunning = huma.Error409Conflict("No step is running.")

func (c *Core) registerThreads(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-threads",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/threads",
		Summary:     "List the threads of a project with their status",
	}, c.listThreads)

	huma.Register(api, huma.Operation{
		OperationID: "get-thread",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/threads/{thread}",
		Summary:     "Get one thread with its messages, steps and requests",
	}, c.getThread)

	huma.Register(api, huma.Operation{
		OperationID:   "resolve-thread",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/threads/{thread}/resolve",
		Summary:       "Mark a thread as resolved. A running step ends and open requests close.",
		DefaultStatus: http.StatusNoContent,
	}, c.resolveThread)

	huma.Register(api, huma.Operation{
		OperationID:   "reopen-thread",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/threads/{thread}/reopen",
		Summary:       "Return a resolved thread to idle with its history. No step starts.",
		DefaultStatus: http.StatusNoContent,
	}, c.reopenThread)

	huma.Register(api, huma.Operation{
		OperationID:   "stop-thread",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/threads/{thread}/stop",
		Summary:       "End the running step of a thread",
		DefaultStatus: http.StatusNoContent,
	}, c.stopThread)

	huma.Register(api, huma.Operation{
		OperationID:   "stop-coordinator",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/stop",
		Summary:       "End the running step of the coordinator",
		DefaultStatus: http.StatusNoContent,
	}, c.stopCoordinator)

	huma.Register(api, huma.Operation{
		OperationID: "get-step",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/steps/{step}",
		Summary:     "Get one step with its tool calls and its output",
	}, c.getStep)
}

func (c *Core) listThreads(ctx context.Context, in *projectID) (*threadsOutput, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	threads, err := c.threads(ctx, in.Project)
	return &threadsOutput{Body: threads}, err
}

func (c *Core) getThread(ctx context.Context, in *threadID) (*threadOutput, error) {
	thread, err := c.thread(ctx, in.Project, in.Thread)
	if err != nil {
		return nil, err
	}

	flags, err := c.queries.ThreadFlags(ctx, &thread.ID)
	if err != nil {
		return nil, err
	}

	messages, err := c.queries.ThreadMessages(ctx, &thread.ID)
	if err != nil {
		return nil, err
	}

	steps, err := c.queries.ThreadSteps(ctx, &thread.ID)
	if err != nil {
		return nil, err
	}

	requests, err := c.queries.ThreadRequests(ctx, &thread.ID)
	if err != nil {
		return nil, err
	}

	shown, err := c.presentMessages(ctx, messages)
	if err != nil {
		return nil, err
	}

	draft, err := c.draft(ctx, conversation{project: thread.ProjectID, thread: &thread.ID})
	if err != nil {
		return nil, err
	}

	return &threadOutput{Body: ThreadView{
		Thread:   presentThread(thread, flags.Waiting, flags.Working),
		Code:     c.code(ctx, thread),
		Running:  thread.Environment && c.box.Running(ctx, environmentName(thread.ID)),
		Messages: shown,
		Steps:    c.presentSteps(steps),
		Requests: presentRequests(requests),
		Draft:    draft,
	}}, nil
}

func (c *Core) resolveThread(ctx context.Context, in *threadID) (*struct{}, error) {
	thread, err := c.thread(ctx, in.Project, in.Thread)
	if err != nil {
		return nil, err
	}

	c.stop(ctx, conversation{project: thread.ProjectID, thread: &thread.ID})

	reason := "The owner resolved the thread."
	if _, err := c.queries.CloseThreadRequests(ctx, db.CloseThreadRequestsParams{ThreadID: &thread.ID, Outcome: &reason}); err != nil {
		return nil, err
	}

	if _, err := c.queries.ResolveThread(ctx, thread.ID); err != nil {
		return nil, err
	}

	c.removeEnvironment(ctx, thread)
	c.leaveAbout(ctx, thread, "The owner resolved thread "+quoted(thread)+"."+c.publication(ctx, thread))
	c.changedRequests(thread.ProjectID)

	return nil, nil
}

func (c *Core) reopenThread(ctx context.Context, in *threadID) (*struct{}, error) {
	thread, err := c.thread(ctx, in.Project, in.Thread)
	if err != nil {
		return nil, err
	}

	if _, err := c.queries.ReopenThread(ctx, thread.ID); err != nil {
		return nil, err
	}

	c.changedThreads(thread.ProjectID)
	return nil, nil
}

func (c *Core) stopThread(ctx context.Context, in *threadID) (*struct{}, error) {
	thread, err := c.thread(ctx, in.Project, in.Thread)
	if err != nil {
		return nil, err
	}

	if !c.stop(ctx, conversation{project: thread.ProjectID, thread: &thread.ID}) {
		return nil, errNotRunning
	}

	return nil, nil
}

func (c *Core) stopCoordinator(ctx context.Context, in *projectID) (*struct{}, error) {
	if !c.stop(ctx, conversation{project: in.Project}) {
		return nil, errNotRunning
	}

	return nil, nil
}

func (c *Core) getStep(ctx context.Context, in *stepID) (*stepOutput, error) {
	row, err := c.queries.ProjectStep(ctx, db.ProjectStepParams{ProjectID: in.Project, ID: in.Step})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("This step does not exist.")
	}
	if err != nil {
		return nil, err
	}

	details := StepDetails{Step: presentStep(row), Calls: []providers.Call{}}
	details.Output = row.Output
	json.Unmarshal(row.Log, &details.Calls)

	if live, running := c.live.Load(row.ID); running {
		details.Output = live.(*run).written()
	}

	return &stepOutput{Body: details}, nil
}

func (c *Core) resolve(ctx context.Context, thread db.Thread) (string, error) {
	flags, err := c.queries.ThreadFlags(ctx, &thread.ID)
	if err != nil {
		return "", err
	}

	switch {
	case flags.Working:
		return "The thread still runs a step. Resolve it after the step ends.", nil
	case flags.Waiting:
		return "The thread has a request that waits for the owner. Resolve it after the decision, or close the request first.", nil
	}

	if _, err := c.queries.ResolveThread(ctx, thread.ID); err != nil {
		return "", err
	}

	c.removeEnvironment(ctx, thread)
	c.changedThreads(thread.ProjectID)
	c.notify(ctx, thread.ProjectID, "resolved", thread.Name, linkTo(conversation{project: thread.ProjectID, thread: &thread.ID}))

	published := c.publication(ctx, thread)
	if published != "" {
		published += " Say in Chat whether the branch is published."
	}

	return "The thread is resolved." + published, nil
}

func (c *Core) thread(ctx context.Context, project, id uuid.UUID) (db.Thread, error) {
	thread, err := c.queries.ProjectThread(ctx, db.ProjectThreadParams{ProjectID: project, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return thread, huma.Error404NotFound("This thread does not exist.")
	}

	return thread, err
}

func (c *Core) threads(ctx context.Context, project uuid.UUID) ([]Thread, error) {
	rows, err := c.queries.Threads(ctx, project)
	if err != nil {
		return nil, err
	}

	threads := make([]Thread, len(rows))
	for i, row := range rows {
		threads[i] = presentThread(row.Thread, row.Waiting, row.Working)
	}

	return threads, nil
}

func (c *Core) changedThreads(project uuid.UUID) {
	c.events.Changed(path(project, "/threads"))
	c.events.Changed(path(project, "/chat"))
}

func quoted(thread db.Thread) string {
	return `"` + thread.Name + `" (` + thread.ID.String() + ")"
}

func presentThread(row db.Thread, waiting, working bool) Thread {
	return Thread{
		ID:           row.ID,
		Seq:          row.Seq,
		Project:      row.ProjectID,
		Name:         row.Name,
		Assignment:   row.Assignment,
		Status:       statusOf(row, waiting, working),
		WaitingOn:    row.WaitingOn,
		WaitingUntil: row.WaitingUntil,
		Environment:  row.Environment,
		Branch:       row.Branch,
		At:           row.CreatedAt,
	}
}

func (c *Core) presentSteps(rows []db.Step) []Step {
	steps := make([]Step, len(rows))

	for i, row := range rows {
		steps[i] = presentStep(row)

		if live, running := c.live.Load(row.ID); running {
			steps[i].Output = live.(*run).written()
		}
	}

	return steps
}

func presentStep(row db.Step) Step {
	step := Step{
		ID:        row.ID,
		Seq:       row.Seq,
		Thread:    row.ThreadID,
		State:     row.State,
		Summary:   row.Summary,
		Threads:   append([]uuid.UUID{}, row.Threads...),
		Provider:  row.Provider,
		Model:     providers.Choice{Provider: row.Provider, Model: row.Model, Effort: row.Effort}.Name(),
		Error:     row.Error,
		StartedAt: row.StartedAt,
		EndedAt:   row.EndedAt,
	}

	return step
}
