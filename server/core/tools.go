package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/providers"
)

const waits = "This waits for the owner. End your turn now. You get the answer in a later message."

type threadArgument struct {
	Thread uuid.UUID `json:"thread"`
}

func shared(c *Core) []tool {
	return []tool{
		{
			name:        "read_history",
			description: "Read older messages of this conversation, newest first. Use it when the answer depends on something that was said earlier.",
			schema:      `{"type":"object","properties":{"before":{"type":"integer","description":"Return messages with a number below this one"},"search":{"type":"string","description":"Return only messages that contain this text"}}}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Before *int64  `json:"before"`
				Search *string `json:"search"`
			}) (string, error) {
				messages, err := c.queries.History(ctx, db.HistoryParams{
					ProjectID: r.conv.project,
					ThreadID:  r.conv.thread,
					Limit:     30,
					Before:    arguments.Before,
					Search:    arguments.Search,
				})
				if err != nil {
					return "", err
				}

				var text strings.Builder
				for _, message := range messages {
					fmt.Fprintf(&text, "%s (message %d, %s):\n%s\n\n", author(message.Author), message.Seq, message.CreatedAt.Format("2006-01-02 15:04"), c.render(ctx, message))
				}

				return orNone(text.String()), nil
			}),
		},
		{
			name:        "list_files",
			description: "List the files and folders of the project. They come from Chat, from threads and from direct uploads.",
			schema:      `{"type":"object"}`,
			call: typed(func(ctx context.Context, r *run, _ struct{}) (string, error) {
				files, err := c.queries.Files(ctx, r.conv.project)
				if err != nil {
					return "", err
				}

				var text strings.Builder
				for _, file := range files {
					kind := "file"
					if file.Folder {
						kind = "folder"
					}

					fmt.Fprintf(&text, "- %s %q, id %s", kind, file.Name, file.ID)
					if file.ParentID != nil {
						fmt.Fprintf(&text, ", in folder %s", file.ParentID)
					}
					if !file.Folder {
						fmt.Fprintf(&text, ", %s, %d bytes", file.MediaType, file.Size)
					}
					text.WriteString("\n")
				}

				return orNone(text.String()), nil
			}),
		},
		{
			name:        "read_file",
			description: "Read one project file by its id. Text comes back as text and an image comes back as an image.",
			schema:      `{"type":"object","properties":{"file":{"type":"string","description":"Id of the file"}},"required":["file"]}`,
			call:        c.readFile,
		},
		{
			name:        "ask_owner",
			description: "Ask the owner for a decision or for information that blocks the work. The question appears in Chat and in Inbox. Ask one clear question.",
			schema:      `{"type":"object","properties":{"question":{"type":"string"}},"required":["question"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Question string `json:"question"`
			}) (string, error) {
				_, err := c.open(ctx, r.conv, &r.step.ID, "question", shorten(firstLine(arguments.Question), 120), Payload{Question: arguments.Question})

				return waits, err
			}),
		},
		{
			name:        "list_connections",
			description: "List the services that this project can use, with their accounts and selected resources. A service that is not in the list is not connected.",
			schema:      `{"type":"object"}`,
			call: typed(func(ctx context.Context, r *run, _ struct{}) (string, error) {
				return c.connectionList(ctx, r.project.ID)
			}),
		},
		{
			name:        "ask_for_resources",
			description: "Ask the owner to connect resources that this project does not have, for example repositories. Name every resource that the work needs in one call and say why. The work that needs them waits for the owner.",
			schema:      `{"type":"object","properties":{"connector":{"type":"string","description":"Name of the connector from list_connections"},"account":{"type":"string","description":"Id of the account. Give it when the project uses several accounts of the connector."},"resources":{"type":"array","items":{"type":"string"},"description":"For example owner/repository"},"reason":{"type":"string"}},"required":["connector","resources","reason"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Connector string   `json:"connector"`
				Account   string   `json:"account"`
				Resources []string `json:"resources"`
				Reason    string   `json:"reason"`
			}) (string, error) {
				return c.requestResources(ctx, r, arguments.Connector, arguments.Account, arguments.Resources, arguments.Reason)
			}),
		},
		{
			name:        "list_requests",
			description: "List the requests that wait for the owner's decision.",
			schema:      `{"type":"object"}`,
			call: typed(func(ctx context.Context, r *run, _ struct{}) (string, error) {
				return c.requestList(ctx, r.conv), nil
			}),
		},
	}
}

func coordinatorTools(c *Core) []tool {
	return []tool{
		{
			name:        "start_thread",
			description: "Start a thread for one piece of work. The thread works in its own context and reports back. Give it everything that it needs in the assignment, because it does not see Chat. A thread that must run a command, open an archive or change code needs an environment. Give repositories for work on code. Each one must be selected for the project.",
			schema:      `{"type":"object","properties":{"name":{"type":"string","description":"Short name that the owner sees, for example Export error"},"assignment":{"type":"string","description":"The work, the expected outcome and the limits, for example draft only"},"environment":{"type":"boolean","description":"True when the work must run something"},"repositories":{"type":"array","items":{"type":"string"},"description":"Repositories that the thread gets as fresh clones, for example owner/name"},"continue_thread":{"type":"string","description":"Id of an earlier code thread. The new thread continues from the branch that the server saved for it."},"provider":{"type":"string","description":"Provider of a model from list_models. Give provider, model and effort only when the project lets you choose."},"model":{"type":"string","description":"Id of the model from list_models"},"effort":{"type":"string","description":"One effort level of the model from list_models"}},"required":["name","assignment"]}`,
			call:        typed(c.startThread),
		},
		{
			name:        "message_thread",
			description: "Pass a correction, a follow-up or new information to a thread. A running step is not stopped. The thread reads the message when its step ends.",
			schema:      `{"type":"object","properties":{"thread":{"type":"string"},"message":{"type":"string"}},"required":["thread","message"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Thread  uuid.UUID `json:"thread"`
				Message string    `json:"message"`
			}) (string, error) {
				thread, err := c.touch(ctx, r, arguments.Thread)
				if err != nil {
					return "", err
				}

				conv := conversation{project: r.project.ID, thread: &thread.ID}
				_, running := c.queries.RunningStep(ctx, db.RunningStepParams{ProjectID: r.project.ID, ThreadID: &thread.ID})

				c.post(ctx, r, conv, "coordinator", arguments.Message)
				c.tell(ctx, conv, "The coordinator wrote:\n"+arguments.Message)

				if running == nil {
					return "The thread's step is running. The thread reads your message when the step ends. Tell the owner that the correction waits.", nil
				}

				return "The thread got your message and continues.", nil
			}),
		},
		{
			name:        "stop_thread",
			description: "End the current step of a thread. Use it only when the owner asks to stop the thread.",
			schema:      `{"type":"object","properties":{"thread":{"type":"string"}},"required":["thread"]}`,
			call: typed(func(ctx context.Context, r *run, arguments threadArgument) (string, error) {
				thread, err := c.touch(ctx, r, arguments.Thread)
				if err != nil {
					return "", err
				}

				if !c.stop(ctx, conversation{project: r.project.ID, thread: &thread.ID}) {
					return "The thread has no running step.", nil
				}

				return "The step of the thread is stopped.", nil
			}),
		},
		{
			name:        "resolve_thread",
			description: "Mark a thread as resolved after you delivered the requested outcome in Chat. The task that started the thread stays active.",
			schema:      `{"type":"object","properties":{"thread":{"type":"string"}},"required":["thread"]}`,
			call: typed(func(ctx context.Context, r *run, arguments threadArgument) (string, error) {
				thread, err := c.touch(ctx, r, arguments.Thread)
				if err != nil {
					return "", err
				}

				return c.resolve(ctx, thread)
			}),
		},
		{
			name:        "list_threads",
			description: "List the threads of the project with their status and latest report.",
			schema:      `{"type":"object"}`,
			call: typed(func(ctx context.Context, r *run, _ struct{}) (string, error) {
				return c.threadList(ctx, r.project.ID), nil
			}),
		},
		{
			name:        "read_thread",
			description: "Read the assignment and the latest messages of one thread.",
			schema:      `{"type":"object","properties":{"thread":{"type":"string"}},"required":["thread"]}`,
			call: typed(func(ctx context.Context, r *run, arguments threadArgument) (string, error) {
				thread, err := c.touch(ctx, r, arguments.Thread)
				if err != nil {
					return "", err
				}

				messages, err := c.queries.RecentMessages(ctx, db.RecentMessagesParams{ProjectID: r.project.ID, ThreadID: &thread.ID, Limit: 20})
				if err != nil {
					return "", err
				}

				var text strings.Builder
				fmt.Fprintf(&text, "Assignment:\n%s\n\nLatest messages, newest first:\n", thread.Assignment)
				for _, message := range messages {
					fmt.Fprintf(&text, "\n%s:\n%s\n", author(message.Author), shorten(message.Body, 4000))
				}

				return text.String(), nil
			}),
		},
		{
			name:        "list_models",
			description: "List the models of the signed-in providers with their effort levels. When the project lets you choose, pick one model and one effort level for a thread.",
			schema:      `{"type":"object"}`,
			call: typed(func(ctx context.Context, r *run, _ struct{}) (string, error) {
				if r.project.ThreadProvider != nil {
					return "The owner chose one model for all threads of this project. You do not choose.", nil
				}

				ready, err := c.providers.Ready(ctx)
				if err != nil {
					return "", err
				}

				var text strings.Builder
				for _, provider := range ready {
					for _, model := range provider.Models {
						fmt.Fprintf(&text, "- %s · %s: provider %s, model %s, effort %s\n", provider.Label, model.Name, provider.Name, model.ID, strings.Join(model.Efforts, " or "))
					}
				}

				return orNone(text.String()), nil
			}),
		},
		{
			name:        "set_thread_model",
			description: "Choose a model and an effort level from list_models for the next steps of a thread. The running step finishes with its model.",
			schema:      `{"type":"object","properties":{"thread":{"type":"string"},"provider":{"type":"string"},"model":{"type":"string"},"effort":{"type":"string"}},"required":["thread","provider","model","effort"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Thread uuid.UUID `json:"thread"`
				providers.Choice
			}) (string, error) {
				thread, err := c.touch(ctx, r, arguments.Thread)
				if err != nil {
					return "", err
				}

				choice, err := c.chosen(ctx, r.project, arguments.Choice)
				if err != nil || choice == nil {
					return "The owner chose one model for all threads of this project. Nothing changed.", err
				}

				provider, model, effort := columns(choice)

				err = c.queries.SetThreadModel(ctx, db.SetThreadModelParams{ID: thread.ID, Provider: provider, Model: model, Effort: effort})
				return "The next step of the thread uses this model.", err
			}),
		},
		{
			name:        "save_goal",
			description: "Save the project goal as one short sentence. Use it after the owner's first answer and when the goal changes.",
			schema:      `{"type":"object","properties":{"goal":{"type":"string"}},"required":["goal"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Goal string `json:"goal"`
			}) (string, error) {
				goal := strings.TrimSpace(arguments.Goal)

				if err := c.queries.SetProjectGoal(ctx, db.SetProjectGoalParams{ID: r.project.ID, Goal: goal}); err != nil {
					return "", err
				}

				return "Saved.", c.note(ctx, r.project.ID, "goal", goal)
			}),
		},
		{
			name:        "save_instruction",
			description: "Save a standing rule of the owner as a project instruction. Give the id of an earlier instruction in replaces when the new rule changes it.",
			schema:      `{"type":"object","properties":{"instruction":{"type":"string"},"replaces":{"type":"string","description":"Id of the instruction that this one replaces"}},"required":["instruction"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Instruction string `json:"instruction"`
				Replaces    string `json:"replaces"`
			}) (string, error) {
				if old, err := uuid.Parse(arguments.Replaces); err == nil {
					c.queries.DeleteInstruction(ctx, db.DeleteInstructionParams{ProjectID: r.project.ID, ID: old})
				}

				if _, err := c.queries.AddInstruction(ctx, db.AddInstructionParams{ProjectID: r.project.ID, Body: arguments.Instruction}); err != nil {
					return "", err
				}

				c.events.Changed(path(r.project.ID, "/context"))
				return "Saved.", c.note(ctx, r.project.ID, "instruction", arguments.Instruction)
			}),
		},
		{
			name:        "save_memory",
			description: "Save a useful fact or decision to the project memory for later work. Give the id of an earlier entry in replaces when the fact changed.",
			schema:      `{"type":"object","properties":{"memory":{"type":"string"},"replaces":{"type":"string","description":"Id of the entry that this one replaces"}},"required":["memory"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Memory   string `json:"memory"`
				Replaces string `json:"replaces"`
			}) (string, error) {
				if old, err := uuid.Parse(arguments.Replaces); err == nil {
					c.queries.DeleteMemory(ctx, db.DeleteMemoryParams{ProjectID: r.project.ID, ID: old})
				}

				if _, err := c.queries.AddMemory(ctx, db.AddMemoryParams{ProjectID: r.project.ID, Body: arguments.Memory}); err != nil {
					return "", err
				}

				c.events.Changed(path(r.project.ID, "/context"))
				return "Saved.", c.note(ctx, r.project.ID, "memory", arguments.Memory)
			}),
		},
		{
			name:        "return_request",
			description: "After Restore, return a request that is still needed to Chat and Inbox.",
			schema:      `{"type":"object","properties":{"request":{"type":"string"}},"required":["request"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Request uuid.UUID `json:"request"`
			}) (string, error) {
				returned, err := c.queries.ReturnRequest(ctx, db.ReturnRequestParams{ProjectID: r.project.ID, ID: arguments.Request})
				if err != nil || returned == 0 {
					return "This request does not wait for the check.", err
				}

				c.changedRequests(r.project.ID)
				return "The request is back in Chat and Inbox.", nil
			}),
		},
		{
			name:        "close_request",
			description: "Close a request that new information made unnecessary. The waiting operation is never made. Say the reason in Chat.",
			schema:      `{"type":"object","properties":{"request":{"type":"string"},"reason":{"type":"string"}},"required":["request","reason"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Request uuid.UUID `json:"request"`
				Reason  string    `json:"reason"`
			}) (string, error) {
				request, err := c.queries.Request(ctx, arguments.Request)
				if err != nil || request.ProjectID != r.project.ID {
					return "", errors.New("this project has no request with this id")
				}

				closed, err := c.closeRequest(ctx, request.ID, arguments.Reason)
				if err != nil || !closed {
					return "The request was already settled. Nothing changed.", err
				}

				return "The request is closed. The operation was not made. Tell the owner the reason in Chat.", nil
			}),
		},
	}
}

type startInput struct {
	Name         string   `json:"name"`
	Assignment   string   `json:"assignment"`
	Environment  bool     `json:"environment"`
	Repositories []string `json:"repositories"`
	Continue     string   `json:"continue_thread"`

	providers.Choice
}

func (c *Core) startThread(ctx context.Context, r *run, in startInput) (string, error) {
	choice, err := c.chosen(ctx, r.project, in.Choice)
	if err != nil {
		return "", err
	}

	provider, model, effort := columns(choice)

	repositories, err := c.clones(ctx, r.project.ID, in.Repositories, in.Continue)
	if err != nil {
		return "", err
	}

	thread := db.CreateThreadParams{
		ProjectID:    r.project.ID,
		Name:         strings.TrimSpace(in.Name),
		Assignment:   in.Assignment,
		Provider:     provider,
		Model:        model,
		Effort:       effort,
		Environment:  in.Environment || len(repositories) > 0,
		Repositories: json.RawMessage("[]"),
		Secret:       newToken(),
	}

	if len(repositories) > 0 {
		thread.Repositories, _ = json.Marshal(repositories)
		thread.Branch = branchFor(thread.Name)
	}

	created, err := c.queries.CreateThread(ctx, thread)
	if err != nil {
		return "", err
	}

	conv := conversation{project: r.project.ID, thread: &created.ID}
	c.changedThreads(r.project.ID)

	if created.Environment {
		allowed, err := c.queries.Allowed(ctx, db.AllowedParams{ProjectID: r.project.ID, Connector: environments, Tool: "start"})
		if err != nil {
			return "", err
		}

		if !allowed {
			_, err := c.open(ctx, conv, &r.step.ID, "environment", "Run code for “"+created.Name+"” in an environment", Payload{Reason: shorten(in.Assignment, 600)})

			return fmt.Sprintf("Thread %q is created. Its id is %s. It needs an environment and the owner decides on that in a request. The thread starts after the owner allows it. Tell the owner that the work waits.", created.Name, created.ID), err
		}
	}

	c.tell(ctx, conv, "Start your assignment.")
	return fmt.Sprintf("Thread %q started. Its id is %s. It reports to you when a step ends.", created.Name, created.ID), nil
}

func (c *Core) clones(ctx context.Context, project uuid.UUID, names []string, earlier string) ([]Repository, error) {
	if source, err := uuid.Parse(earlier); err == nil {
		thread, err := c.threadOf(ctx, project, source)
		if err != nil {
			return nil, err
		}

		continued := repositoriesOf(thread)
		for i := range continued {
			continued[i] = Repository{Account: continued[i].Account, Resource: continued[i].Resource, From: &thread.ID, Start: thread.Branch}
		}

		return continued, nil
	}

	accounts, err := c.queries.ProjectAccounts(ctx, project)
	if err != nil {
		return nil, err
	}

	selected, err := c.queries.ProjectResources(ctx, project)
	if err != nil {
		return nil, err
	}

	var repositories []Repository

	for _, name := range names {
		index := slices.IndexFunc(selected, func(resource db.ProjectResource) bool {
			hosted := slices.ContainsFunc(accounts, func(account db.Account) bool {
				connector, known := connectors.Find(account.Connector)
				return known && connector.Host != nil && account.ID == resource.AccountID
			})

			return hosted && strings.EqualFold(resource.Resource, name)
		})
		if index < 0 {
			return nil, fmt.Errorf("the repository %s is not selected for this project. Call ask_for_resources. The thread gets no clone until the owner connects the repository", name)
		}

		repositories = append(repositories, Repository{Account: selected[index].AccountID, Resource: selected[index].Resource})
	}

	return repositories, nil
}

func (c *Core) applyEnvironment(ctx context.Context, row db.Request, request Request) error {
	conv := conversation{project: row.ProjectID, thread: row.ThreadID}

	switch request.Decision.Choice {
	case "deny":
		thread, err := c.queries.Thread(ctx, *row.ThreadID)
		if err != nil {
			return err
		}

		c.queries.ResolveThread(ctx, thread.ID)
		c.changedThreads(row.ProjectID)
		c.leaveAbout(ctx, thread, "The owner denied the environment for thread "+quoted(thread)+". The thread did not start and the work was not done. Say this in Chat.")
		c.wake(conversation{project: row.ProjectID})

		return nil

	case "always":
		if err := c.queries.Allow(ctx, db.AllowParams{ProjectID: row.ProjectID, Connector: environments, Tool: "start"}); err != nil {
			return err
		}

		c.events.Changed(path(row.ProjectID, "/access"))
	}

	c.tell(ctx, conv, "Start your assignment.")
	return nil
}

func codeTools(c *Core, r *run) []tool {
	tools := []tool{{
		name:        "deliver_file",
		description: "Give the owner a file from your environment, for example a screenshot, a recording or a report. The file appears in this thread and in the files of the project.",
		schema:      `{"type":"object","properties":{"path":{"type":"string","description":"Path of the file in the environment"}},"required":["path"]}`,
		call: typed(func(ctx context.Context, r *run, arguments struct {
			Path string `json:"path"`
		}) (string, error) {
			return c.deliverFromEnvironment(ctx, r, arguments.Path)
		}),
	}}

	offered := map[string]bool{}

	for _, repository := range repositoriesOf(*r.thread) {
		account, err := c.queries.Account(context.Background(), repository.Account)
		if err != nil {
			continue
		}

		connector, known := connectors.Find(account.Connector)
		if !known || connector.Host == nil || offered[connector.Name] {
			continue
		}
		offered[connector.Name] = true

		tools = append(tools, tool{
			name:        connector.Name + "__" + publishTool,
			title:       "Published a branch in " + connector.Label,
			description: "Send the saved commits of your branch to the code host. Commit your work first. Commits are saved when a step ends, so publish in a later step. This is a write tool and the owner decides. After it, open a pull request with the tool of the code host.",
			schema:      `{"type":"object","properties":{"repository":{"type":"string","description":"For example owner/name"}},"required":["repository"]}`,
			call: func(ctx context.Context, r *run, raw json.RawMessage) (*mcp.CallToolResult, error) {
				wanted := call{connector: connector, tool: publishTool, inputs: raw}

				for _, cloned := range repositoriesOf(*r.thread) {
					if strings.EqualFold(cloned.Resource, connectors.Pick(raw, "repository")) {
						wanted.account = &cloned.Account
					}
				}

				result, err := c.operate(ctx, r.conv, &r.step.ID, wanted, false)
				if errors.Is(err, errWaits) {
					return say(waits), nil
				}
				if err != nil {
					return nil, err
				}

				return present(result), nil
			},
		})
	}

	return tools
}

func threadTools(c *Core) []tool {
	return []tool{
		{
			name:        "wait_on_others",
			description: "Say that the work waits for another person or for an outside event, for example the reply of a task author. Then end your turn.",
			schema:      `{"type":"object","properties":{"reason":{"type":"string","description":"What is missing and who can supply it"}},"required":["reason"]}`,
			call: typed(func(ctx context.Context, r *run, arguments struct {
				Reason string `json:"reason"`
			}) (string, error) {
				err := c.queries.SetThreadWaiting(ctx, db.SetThreadWaitingParams{ID: r.thread.ID, WaitingOn: &arguments.Reason})
				c.changedThreads(r.project.ID)

				return "Noted. End your turn with your report.", err
			}),
		},
	}
}

func (c *Core) readFile(ctx context.Context, r *run, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var arguments struct {
		File uuid.UUID `json:"file"`
	}
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, err
	}

	file, err := c.queries.File(ctx, db.FileParams{ProjectID: r.conv.project, ID: arguments.File})
	if errors.Is(err, pgx.ErrNoRows) || file.Folder {
		return nil, errors.New("this project has no file with this id")
	}
	if err != nil {
		return nil, err
	}

	if file.Size > 5<<20 {
		return nil, fmt.Errorf("the file %q is larger than 5 MB. A thread with an environment can open it", file.Name)
	}

	content, err := os.ReadFile(c.filePath(r.conv.project, file.ID))
	if err != nil {
		return nil, err
	}

	if strings.HasPrefix(file.MediaType, "image/") {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: content, MIMEType: file.MediaType}}}, nil
	}

	return say(string(content)), nil
}

func (c *Core) chosen(ctx context.Context, project db.Project, choice providers.Choice) (*providers.Choice, error) {
	if project.ThreadProvider != nil || choice == (providers.Choice{}) {
		return nil, nil
	}

	ready, err := c.providers.Ready(ctx)
	if err != nil {
		return nil, err
	}

	signedIn := slices.ContainsFunc(ready, func(provider providers.Provider) bool { return provider.Name == choice.Provider })
	if !signedIn || !choice.Known() {
		return nil, errors.New("list_models has no model with this provider, model and effort. Use list_models")
	}

	return &choice, nil
}

func (c *Core) touch(ctx context.Context, r *run, id uuid.UUID) (db.Thread, error) {
	thread, err := c.threadOf(ctx, r.project.ID, id)
	if err != nil {
		return thread, err
	}

	return thread, c.queries.AddStepThread(ctx, db.AddStepThreadParams{ID: r.step.ID, Thread: thread.ID})
}

func (c *Core) threadOf(ctx context.Context, project, id uuid.UUID) (db.Thread, error) {
	thread, err := c.queries.ProjectThread(ctx, db.ProjectThreadParams{ProjectID: project, ID: id})
	if err != nil {
		return thread, errors.New("this project has no thread with this id. Use list_threads")
	}

	return thread, nil
}

func (c *Core) connectionList(ctx context.Context, project uuid.UUID) (string, error) {
	accounts, err := c.queries.ProjectAccounts(ctx, project)
	if err != nil {
		return "", err
	}

	resources, err := c.queries.ProjectResources(ctx, project)
	if err != nil {
		return "", err
	}

	var text strings.Builder
	used := map[string]bool{}

	for _, account := range accounts {
		connector, known := connectors.Find(account.Connector)
		if !known {
			continue
		}
		used[connector.Name] = true

		fmt.Fprintf(&text, "- %s (connector %s), account %q, id %s.", connector.Label, connector.Name, account.Name, account.ID)

		switch {
		case connector.Events == nil:
			text.WriteString(" It sends no events to this server.")
		case account.DeliveredAt == nil:
			text.WriteString(" No event reached this server yet. The owner must register the webhook in Settings, Connectors.")
		default:
			fmt.Fprintf(&text, " Events: %s. Last delivery: %s.", strings.Join(connector.Events.Kinds, ", "), account.DeliveredAt.Format(time.RFC3339))
		}

		if connector.Resource != nil {
			var selected []string
			for _, resource := range resources {
				if resource.AccountID == account.ID {
					selected = append(selected, resource.Resource)
				}
			}

			fmt.Fprintf(&text, " Selected %s: %s. Nothing else of this account can be used.", strings.ToLower(connector.Resource.Label), orNone(strings.Join(selected, ", ")))
		}

		text.WriteString("\n")
	}

	var others []string
	for _, connector := range connectors.All() {
		if !used[connector.Name] {
			others = append(others, connector.Label)
		}
	}

	if text.Len() == 0 {
		text.WriteString("This project has no connections.\n")
	}
	if len(others) > 0 {
		fmt.Fprintf(&text, "The owner can connect these in Settings: %s.\n", strings.Join(others, ", "))
	}

	return text.String(), nil
}

func (c *Core) requestResources(ctx context.Context, r *run, name, account string, resources []string, reason string) (string, error) {
	connector, known := connectors.Find(name)
	if !known || connector.Resource == nil {
		return "", errors.New("this connector has no resources to select. Use list_connections")
	}

	var only *uuid.UUID
	if id, err := uuid.Parse(account); err == nil {
		only = &id
	}

	accounts, err := c.selected(ctx, r.project.ID, connector, only)
	if err != nil {
		return "", err
	}
	if len(accounts) != 1 {
		return "", fmt.Errorf("give the id of one %s account that this project uses. Use list_connections", connector.Label)
	}

	selected, err := c.queries.ProjectResources(ctx, r.project.ID)
	if err != nil {
		return "", err
	}

	absent := missing(selected, accounts[0].ID, resources)
	if len(absent) == 0 {
		return "The project already has these resources.", nil
	}

	if err := c.askResources(ctx, r.conv, &r.step.ID, connector, accounts[0], absent, reason); !errors.Is(err, errWaits) {
		return "", err
	}

	return waits, nil
}
