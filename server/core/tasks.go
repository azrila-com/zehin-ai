package core

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/robfig/cron/v3"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/server/db"
)

const tick = 20 * time.Second

type Task struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Instructions string     `json:"instructions"`
	Trigger      string     `json:"trigger" enum:"schedule,event,check"`
	Occurs       string     `json:"occurs" doc:"The trigger in plain words" example:"Every day at 09:00"`
	Paused       bool       `json:"paused"`
	NextAt       *time.Time `json:"nextAt"`
	LastAt       *time.Time `json:"lastAt"`
}

type tasksOutput struct {
	Body []Task `nullable:"false"`
}

type taskID struct {
	Project uuid.UUID `path:"project"`
	Task    uuid.UUID `path:"task"`
}

type timeZoneInput struct {
	Body struct {
		TimeZone string `json:"timeZone" example:"Asia/Baku"`
	}
}

type taskInput struct {
	Task         uuid.UUID       `json:"task"`
	Name         string          `json:"name"`
	Instructions string          `json:"instructions"`
	When         string          `json:"when"`
	Schedule     string          `json:"schedule"`
	Connector    string          `json:"connector"`
	Account      string          `json:"account"`
	Events       []string        `json:"events"`
	Tool         string          `json:"tool"`
	Inputs       json.RawMessage `json:"inputs"`
	Minutes      int32           `json:"interval_minutes"`
	Reason       string          `json:"reason"`
}

var errNoTask = huma.Error404NotFound("This task does not exist.")

func (c *Core) registerTasks(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-tasks",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/tasks",
		Summary:     "List the scheduled tasks of a project",
	}, c.listTasks)

	huma.Register(api, huma.Operation{
		OperationID:   "pause-task",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/tasks/{task}/pause",
		Summary:       "Pause a task. It starts no run until it is resumed.",
		DefaultStatus: http.StatusNoContent,
	}, c.pauseTask)

	huma.Register(api, huma.Operation{
		OperationID:   "resume-task",
		Method:        http.MethodPost,
		Path:          "/api/projects/{project}/tasks/{task}/resume",
		Summary:       "Resume a task with its current instructions and trigger",
		DefaultStatus: http.StatusNoContent,
	}, c.resumeTask)

	huma.Register(api, huma.Operation{
		OperationID:   "set-time-zone",
		Method:        http.MethodPut,
		Path:          "/api/time-zone",
		Summary:       "Set the time zone of the owner. Every timed task uses it.",
		DefaultStatus: http.StatusNoContent,
	}, c.setTimeZone)
}

func (c *Core) listTasks(ctx context.Context, in *projectID) (*tasksOutput, error) {
	rows, err := c.queries.Tasks(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	tasks := []Task{}
	for _, row := range rows {
		if !row.Approved {
			continue
		}

		tasks = append(tasks, Task{
			ID:           row.ID,
			Name:         row.Name,
			Instructions: row.Instructions,
			Trigger:      row.Trigger,
			Occurs:       row.Occurs,
			Paused:       row.Paused,
			NextAt:       row.NextAt,
			LastAt:       row.LastAt,
		})
	}

	return &tasksOutput{Body: tasks}, nil
}

func (c *Core) pauseTask(ctx context.Context, in *taskID) (*struct{}, error) {
	paused, err := c.queries.PauseTask(ctx, db.PauseTaskParams{ProjectID: in.Project, ID: in.Task})

	return c.changedTasks(in.Project, paused, err)
}

func (c *Core) resumeTask(ctx context.Context, in *taskID) (*struct{}, error) {
	task, err := c.queries.Task(ctx, db.TaskParams{ProjectID: in.Project, ID: in.Task})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoTask
	}
	if err != nil {
		return nil, err
	}

	next, err := c.following(ctx, task)
	if err != nil {
		return nil, err
	}

	resumed, err := c.queries.ResumeTask(ctx, db.ResumeTaskParams{ProjectID: in.Project, ID: in.Task, NextAt: next})

	return c.changedTasks(in.Project, resumed, err)
}

func (c *Core) setTimeZone(ctx context.Context, in *timeZoneInput) (*struct{}, error) {
	if _, err := time.LoadLocation(in.Body.TimeZone); err != nil || in.Body.TimeZone == "" {
		return nil, huma.Error422UnprocessableEntity("Choose a time zone from the list.")
	}

	if err := c.queries.SetTimeZone(ctx, in.Body.TimeZone); err != nil {
		return nil, err
	}

	timed, err := c.queries.TimedTasks(ctx)
	if err != nil {
		return nil, err
	}

	for _, task := range timed {
		if next, err := c.following(ctx, task); err == nil {
			c.queries.SetTaskNext(ctx, db.SetTaskNextParams{ID: task.ID, NextAt: next})
		}
	}

	c.events.Changed("/api/session")
	c.events.Changed("/api/projects")

	return nil, nil
}

func (c *Core) changedTasks(project uuid.UUID, rows int64, err error) (*struct{}, error) {
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, errNoTask
	}

	c.events.Changed(path(project, "/tasks"))
	return nil, nil
}

func (c *Core) schedule(ctx context.Context) {
	ticking := time.NewTicker(tick)
	defer ticking.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticking.C:
			c.runDue(ctx)
		}
	}
}

func (c *Core) runDue(ctx context.Context) {
	due, err := c.queries.DueTasks(ctx)
	if err != nil {
		slog.Error("due tasks were not read", "error", err)
		return
	}

	for _, task := range due {
		next, err := c.following(ctx, task)
		if err != nil {
			slog.Error("task has no next time", "task", task.ID, "error", err)
			continue
		}

		claimed, err := c.queries.ClaimTask(ctx, db.ClaimTaskParams{ID: task.ID, NextAt: next, NextAt_2: task.NextAt})
		if err != nil || claimed == 0 {
			continue
		}

		c.events.Changed(path(task.ProjectID, "/tasks"))

		if task.Trigger == "check" {
			go c.check(ctx, task)
			continue
		}

		c.tell(ctx, conversation{project: task.ProjectID}, announce(task, "Its time came."))
	}
}

func (c *Core) check(ctx context.Context, task db.Task) {
	conv := conversation{project: task.ProjectID}

	found, err := c.look(ctx, conv, task)
	if errors.Is(err, errWaits) {
		return
	}
	if err != nil {
		found = "The check could not run: " + err.Error()
	}

	sum := sha256.Sum256([]byte(found))
	digest := hex.EncodeToString(sum[:])

	if task.Result != nil && *task.Result == digest {
		return
	}

	c.queries.SetTaskResult(ctx, db.SetTaskResultParams{ID: task.ID, Result: &digest})

	if task.Result != nil {
		c.tell(ctx, conv, announce(task, "The periodic check found a change. The current result:\n"+shorten(found, 20000)))
	}
}

func (c *Core) look(ctx context.Context, conv conversation, task db.Task) (string, error) {
	connector, known := connectors.Find(*task.Connector)
	if !known {
		return "", errors.New("the connector is no longer on this server")
	}

	result, err := c.operate(ctx, conv, nil, call{connector: connector, account: task.AccountID, tool: *task.Tool, inputs: task.Inputs}, false)
	if err != nil {
		return "", err
	}

	return result.Text, nil
}

func (c *Core) following(ctx context.Context, task db.Task) (*time.Time, error) {
	now := time.Now()

	switch task.Trigger {
	case "schedule":
		timetable, err := cron.ParseStandard(*task.Schedule)
		if err != nil {
			return nil, err
		}

		next := timetable.Next(now.In(c.zone(ctx)))
		return &next, nil

	case "check":
		next := now.Add(time.Duration(*task.Minutes) * time.Minute)
		return &next, nil
	}

	return nil, nil
}

func (c *Core) zone(ctx context.Context) *time.Location {
	name, _ := c.queries.TimeZone(ctx)

	location, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return location
}

func announce(task db.Task, cause string) string {
	return fmt.Sprintf("Task %q (id %s, %s) starts work. %s\nInstructions of the task:\n%s\nConnect this run to earlier work of the same task. Continue its thread when one exists.",
		task.Name, task.ID, strings.ToLower(task.Occurs), cause, task.Instructions)
}

func taskTools(c *Core) []tool {
	return []tool{
		{
			name:        "create_task",
			description: "Create a task for recurring work or for work that reacts to an event. Give schedule for a timed task. Give connector for a task that starts when that service sends an event. A fact such as a release day creates no task.",
			schema:      `{"type":"object","properties":{"name":{"type":"string"},"instructions":{"type":"string","description":"What to do at each run. It must be clear without this conversation."},"when":{"type":"string","description":"The trigger in plain words, for example Every day at 09:00"},"schedule":{"type":"string","description":"Cron expression with five fields in the owner's time zone, for example 0 9 * * *"},"connector":{"type":"string","description":"Name of the connector whose events start the task, from list_connections"},"events":{"type":"array","items":{"type":"string"},"description":"Kinds of events that start the task. Leave it out for every event."}},"required":["name","instructions","when"]}`,
			call:        typed(c.createTask),
		},
		{
			name:        "update_task",
			description: "Change the name, the instructions or the trigger of a task. The same task stays. Give only what changes.",
			schema:      `{"type":"object","properties":{"task":{"type":"string"},"name":{"type":"string"},"instructions":{"type":"string"},"when":{"type":"string"},"schedule":{"type":"string"},"events":{"type":"array","items":{"type":"string"}}},"required":["task"]}`,
			call:        typed(c.updateTask),
		},
		{
			name:        "delete_task",
			description: "Delete a task for good when the owner asks to stop it. It starts no more runs.",
			schema:      `{"type":"object","properties":{"task":{"type":"string"}},"required":["task"]}`,
			call: typed(func(ctx context.Context, r *run, arguments taskInput) (string, error) {
				deleted, err := c.queries.DeleteTask(ctx, db.DeleteTaskParams{ProjectID: r.project.ID, ID: arguments.Task})
				if err != nil || deleted == 0 {
					return "This project has no task with this id. Use list_tasks.", err
				}

				c.events.Changed(path(r.project.ID, "/tasks"))
				return "The task is deleted.", nil
			}),
		},
		{
			name:        "list_tasks",
			description: "List the tasks of the project with their trigger, their state and the time of the last event.",
			schema:      `{"type":"object"}`,
			call: typed(func(ctx context.Context, r *run, _ struct{}) (string, error) {
				return c.taskList(ctx, r.project.ID)
			}),
		},
		{
			name:        "propose_check",
			description: "Propose a periodic check when a service cannot send the event to this server. The owner decides on the interval in a request. The server then calls one read tool at the interval and tells you only when the result changes.",
			schema:      `{"type":"object","properties":{"name":{"type":"string"},"instructions":{"type":"string","description":"What to do when the result changes"},"when":{"type":"string","description":"The interval in plain words, for example Every 15 minutes"},"interval_minutes":{"type":"integer","minimum":1},"connector":{"type":"string"},"account":{"type":"string","description":"Id of the account. Give it when the project uses several accounts of the connector."},"tool":{"type":"string","description":"Name of a read tool of the connector, without the connector prefix"},"inputs":{"type":"object","description":"Inputs of the tool"},"reason":{"type":"string","description":"Why an event cannot be used"}},"required":["name","instructions","when","interval_minutes","connector","tool","reason"]}`,
			call:        typed(c.proposeCheck),
		},
	}
}

func (c *Core) createTask(ctx context.Context, r *run, arguments taskInput) (string, error) {
	task := db.CreateTaskParams{
		ProjectID:    r.project.ID,
		Name:         strings.TrimSpace(arguments.Name),
		Instructions: arguments.Instructions,
		Occurs:       arguments.When,
		Events:       append([]string{}, arguments.Events...),
		Approved:     true,
	}

	switch {
	case arguments.Schedule != "":
		task.Trigger, task.Schedule = "schedule", &arguments.Schedule

		next, err := c.following(ctx, db.Task{Trigger: "schedule", Schedule: task.Schedule})
		if err != nil {
			return "", fmt.Errorf("the schedule is not a cron expression with five fields: %w", err)
		}
		task.NextAt = next

	case arguments.Connector != "":
		connector, account, err := c.source(ctx, r, arguments)
		if err != nil {
			return "", err
		}
		if connector.Events == nil {
			return connector.Label + " sends no events to this server. Explain this to the owner and propose a periodic check with propose_check.", nil
		}
		if account.DeliveredAt == nil {
			return "No event from this " + connector.Label + " account reached this server yet. The webhook is probably not registered. Explain this to the owner. The owner registers the webhook in Settings, Connectors. Or propose a periodic check with propose_check.", nil
		}

		task.Trigger, task.Connector, task.AccountID = "event", &connector.Name, &account.ID

	default:
		return "", errors.New("give schedule for a timed task or connector for an event task")
	}

	created, err := c.queries.CreateTask(ctx, task)
	if err != nil {
		return "", err
	}

	c.events.Changed(path(r.project.ID, "/tasks"))
	return fmt.Sprintf("The task %q is created. Its id is %s.", created.Name, created.ID), nil
}

func (c *Core) updateTask(ctx context.Context, r *run, arguments taskInput) (string, error) {
	task, err := c.queries.Task(ctx, db.TaskParams{ProjectID: r.project.ID, ID: arguments.Task})
	if err != nil {
		return "This project has no task with this id. Use list_tasks.", nil
	}

	change := db.UpdateTaskParams{
		ID:           task.ID,
		Name:         cmp.Or(arguments.Name, task.Name),
		Instructions: cmp.Or(arguments.Instructions, task.Instructions),
		Occurs:       cmp.Or(arguments.When, task.Occurs),
		Schedule:     task.Schedule,
		Events:       task.Events,
		NextAt:       task.NextAt,
	}

	if arguments.Events != nil {
		change.Events = arguments.Events
	}

	if arguments.Schedule != "" && task.Trigger == "schedule" {
		change.Schedule = &arguments.Schedule

		next, err := c.following(ctx, db.Task{Trigger: "schedule", Schedule: change.Schedule})
		if err != nil {
			return "", fmt.Errorf("the schedule is not a cron expression with five fields: %w", err)
		}
		change.NextAt = next
	}

	if err := c.queries.UpdateTask(ctx, change); err != nil {
		return "", err
	}

	c.events.Changed(path(r.project.ID, "/tasks"))
	return "The task is changed. One task remains.", nil
}

func (c *Core) proposeCheck(ctx context.Context, r *run, arguments taskInput) (string, error) {
	connector, account, err := c.source(ctx, r, arguments)
	if err != nil {
		return "", err
	}

	_, tools, err := c.connect(ctx, account)
	if err != nil {
		return "", err
	}

	readable := false
	for _, tool := range tools {
		readable = readable || (tool.Name == arguments.Tool && tool.Read)
	}
	if !readable {
		return "", errors.New("a periodic check uses a read tool of the connector. Give the tool name without the connector prefix")
	}

	if arguments.Minutes < 1 {
		return "", errors.New("give the interval in minutes")
	}

	task, err := c.queries.CreateTask(ctx, db.CreateTaskParams{
		ProjectID:    r.project.ID,
		Name:         strings.TrimSpace(arguments.Name),
		Instructions: arguments.Instructions,
		Trigger:      "check",
		Occurs:       arguments.When,
		Minutes:      &arguments.Minutes,
		Connector:    &connector.Name,
		AccountID:    &account.ID,
		Events:       []string{},
		Tool:         &arguments.Tool,
		Inputs:       json.RawMessage(cmp.Or(string(arguments.Inputs), "{}")),
	})
	if err != nil {
		return "", err
	}

	payload := Payload{Connector: connector.Label, Account: account.Name, Interval: strings.ToLower(arguments.When), Reason: arguments.Reason, TaskID: &task.ID}
	if _, err := c.open(ctx, r.conv, &r.step.ID, "interval", "Check "+connector.Label+" "+strings.ToLower(arguments.When), payload); err != nil {
		return "", err
	}

	return waits, nil
}

func (c *Core) applyInterval(ctx context.Context, row db.Request, request Request) error {
	conv := conversation{project: row.ProjectID, thread: row.ThreadID}
	id := *request.Payload.TaskID

	if request.Decision.Choice != "accept" {
		c.queries.DeleteUnapprovedTask(ctx, id)
		c.tell(ctx, conv, "The owner declined the periodic check ("+request.Payload.Interval+"). No check runs.")

		return nil
	}

	task, err := c.queries.Task(ctx, db.TaskParams{ProjectID: row.ProjectID, ID: id})
	if err != nil {
		return err
	}

	next, err := c.following(ctx, task)
	if err != nil {
		return err
	}

	if err := c.queries.ApproveTask(ctx, db.ApproveTaskParams{ID: id, NextAt: next}); err != nil {
		return err
	}

	c.events.Changed(path(row.ProjectID, "/tasks"))
	c.tell(ctx, conv, "The owner accepted the periodic check ("+request.Payload.Interval+"). The server runs it and tells you when the result changes. The agreement gives no permission for a call.")

	return nil
}

func (c *Core) source(ctx context.Context, r *run, arguments taskInput) (*connectors.Connector, db.Account, error) {
	connector, known := connectors.Find(arguments.Connector)
	if !known {
		return nil, db.Account{}, errors.New("this server has no connector with this name. Use list_connections")
	}

	var only *uuid.UUID
	if id, err := uuid.Parse(arguments.Account); err == nil {
		only = &id
	}

	accounts, err := c.selected(ctx, r.project.ID, connector, only)
	if err != nil {
		return nil, db.Account{}, err
	}
	if len(accounts) != 1 {
		return nil, db.Account{}, fmt.Errorf("give the id of one %s account that this project uses. Use list_connections", connector.Label)
	}

	return connector, accounts[0], nil
}

func (c *Core) taskList(ctx context.Context, project uuid.UUID) (string, error) {
	tasks, err := c.queries.Tasks(ctx, project)
	if err != nil {
		return "", err
	}

	var text strings.Builder
	for _, task := range tasks {
		state := "active"
		switch {
		case !task.Approved:
			state = "waits for the owner's decision on the interval"
		case task.Paused:
			state = "paused by the owner"
		}

		fmt.Fprintf(&text, "- %q (id %s). Trigger: %s (%s). State: %s.", task.Name, task.ID, task.Trigger, task.Occurs, state)
		if task.LastAt != nil {
			fmt.Fprintf(&text, " Last start: %s.", task.LastAt.Format(time.RFC3339))
		}
		fmt.Fprintf(&text, " Instructions: %s\n", shorten(task.Instructions, 500))
	}

	return orNone(text.String()), nil
}
