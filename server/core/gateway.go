package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/azrila-com/zehin-ai/connectors"
)

type tool struct {
	name        string
	title       string
	description string
	schema      string
	call        func(ctx context.Context, r *run, arguments json.RawMessage) (*mcp.CallToolResult, error)
}

var unsafe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

var titles = map[string]string{
	"read_history":           "Read earlier messages",
	"list_files":             "Listed the files",
	"read_file":              "Read a file",
	"ask_owner":              "Asked the owner",
	"list_connections":       "Listed the connections",
	"ask_for_resources":      "Asked for resources",
	"list_requests":          "Listed the requests",
	"start_thread":           "Started a thread",
	"message_thread":         "Wrote to a thread",
	"stop_thread":            "Stopped a thread",
	"resolve_thread":         "Resolved a thread",
	"list_threads":           "Listed the threads",
	"read_thread":            "Read a thread",
	"list_combinations":      "Listed the model combinations",
	"set_thread_combination": "Changed the combination of a thread",
	"save_goal":              "Saved the goal",
	"save_instruction":       "Saved an instruction",
	"save_memory":            "Saved a memory entry",
	"close_request":          "Closed a request",
	"return_request":         "Returned a request",
	"wait_on_others":         "Waits on others",
	"deliver_file":           "Delivered a file",
	"create_task":            "Created a task",
	"update_task":            "Changed a task",
	"delete_task":            "Deleted a task",
	"list_tasks":             "Listed the tasks",
	"propose_check":          "Proposed a periodic check",
}

func (c *Core) gateway() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(request *http.Request) *mcp.Server {
		token := strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")

		live, running := c.runs.Load(token)
		if !running {
			return nil
		}

		return live.(*run).server
	}, &mcp.StreamableHTTPOptions{Stateless: true, DisableLocalhostProtection: true})
}

func (c *Core) serve(ctx context.Context, r *run) (*mcp.Server, []string) {
	server := mcp.NewServer(&mcp.Implementation{Name: "zehin", Title: "Zehin AI", Version: "1"}, nil)

	offered, problems := c.connected(ctx, r)
	r.titles = map[string]string{}

	for _, tool := range append(c.tools(r), offered...) {
		r.titles[tool.name] = cmp.Or(tool.title, titles[tool.name], strings.ReplaceAll(tool.name, "_", " "))

		server.AddTool(&mcp.Tool{
			Name:        tool.name,
			Description: tool.description,
			InputSchema: json.RawMessage(tool.schema),
		}, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			result, err := tool.call(ctx, r, request.Params.Arguments)
			if err != nil {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}, nil
			}

			return result, nil
		})
	}

	return server, problems
}

func (c *Core) tools(r *run) []tool {
	tools := shared(c)

	if r.thread == nil {
		return append(append(tools, coordinatorTools(c)...), taskTools(c)...)
	}

	tools = append(tools, threadTools(c)...)
	if r.thread.Environment {
		tools = append(tools, codeTools(c, r)...)
	}

	return tools
}

func (c *Core) connected(ctx context.Context, r *run) ([]tool, []string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	accounts, err := c.queries.ProjectAccounts(ctx, r.project.ID)
	if err != nil {
		return nil, []string{"The server could not read the connections of this project."}
	}

	var tools []tool
	var problems []string
	taken := map[string]bool{}

	for _, account := range accounts {
		connector, known := connectors.Find(account.Connector)
		if !known {
			continue
		}

		handle, only := connector.Name, (*uuid.UUID)(nil)
		if connector.Separate {
			handle, only = strings.ToLower(account.Name), &account.ID
		} else if taken[handle] {
			continue
		}
		for taken[handle] {
			handle += "_2"
		}

		_, offered, err := c.connect(ctx, account)
		if err != nil {
			problems = append(problems, fmt.Sprintf("The connection %q (%s) could not be reached: %v. Its tools are not available in this step.", account.Name, connector.Label, err))
			continue
		}
		taken[handle] = true

		for _, offer := range offered {
			tools = append(tools, c.offer(connector, only, handle, offer))
		}
	}

	return tools, problems
}

func (c *Core) offer(connector *connectors.Connector, only *uuid.UUID, handle string, offer connectors.Tool) tool {
	description := offer.Description
	if !offer.Read {
		description += " This is a write tool. It can need the owner's decision."
	}

	return tool{
		name:        unsafe.ReplaceAllString(handle+"__"+offer.Name, "_"),
		title:       titleOf(offer) + " in " + connector.Label,
		description: description,
		schema:      object(offer.Schema),
		call: func(ctx context.Context, r *run, raw json.RawMessage) (*mcp.CallToolResult, error) {
			wanted := call{connector: connector, account: only, tool: offer.Name, inputs: raw}

			result, err := c.operate(ctx, r.conv, &r.step.ID, wanted, false)
			if errors.Is(err, errWaits) {
				return say(waits), nil
			}
			if err != nil {
				return nil, err
			}

			return present(result), nil
		},
	}
}

func object(schema json.RawMessage) string {
	var fields map[string]any
	if json.Unmarshal(schema, &fields) != nil {
		return `{"type":"object"}`
	}

	fields["type"] = "object"
	fixed, _ := json.Marshal(fields)

	return string(fixed)
}

func present(result *connectors.Result) *mcp.CallToolResult {
	shown := &mcp.CallToolResult{IsError: result.Failed}

	if result.Text != "" || len(result.Images) == 0 {
		shown.Content = append(shown.Content, &mcp.TextContent{Text: result.Text})
	}
	for _, image := range result.Images {
		shown.Content = append(shown.Content, &mcp.ImageContent{Data: image.Data, MIMEType: image.MediaType})
	}

	return shown
}

func typed[Arguments any](call func(ctx context.Context, r *run, arguments Arguments) (string, error)) func(context.Context, *run, json.RawMessage) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, r *run, raw json.RawMessage) (*mcp.CallToolResult, error) {
		var arguments Arguments
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &arguments); err != nil {
				return nil, err
			}
		}

		text, err := call(ctx, r, arguments)
		if err != nil {
			return nil, err
		}

		return say(text), nil
	}
}

func say(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}
