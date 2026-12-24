package providers

import (
	"cmp"
	"encoding/json"
	"strings"
	"time"

	"github.com/azrila-com/zehin-ai/server/db"
)

var claudeWindows = map[string]string{
	"five_hour":        "5 hours",
	"seven_day":        "7 days",
	"seven_day_opus":   "7 days, Opus",
	"seven_day_sonnet": "7 days, Sonnet",
	"overage":          "Extra usage",
}

type claudeLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`

	SessionID string `json:"session_id"`
	Parent    string `json:"parent_tool_use_id"`

	Servers []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"mcp_servers"`

	Event struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`

	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`

	Limit      claudeLimit  `json:"rate_limit_info"`
	UsageLimit *claudeLimit `json:"usage_limit"`

	IsError bool     `json:"is_error"`
	Status  int      `json:"api_error_status"`
	Result  string   `json:"result"`
	Errors  []string `json:"errors"`
}

type claudeLimit struct {
	Status      string   `json:"status"`
	ResetsAt    float64  `json:"resetsAt"`
	ResetsAtAlt float64  `json:"resets_at"`
	Kind        string   `json:"rateLimitType"`
	KindAlt     string   `json:"rate_limit_type"`
	Utilization *float64 `json:"utilization"`
}

type claudeBlock struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	ToolID  string          `json:"tool_use_id"`
	Content json.RawMessage `json:"content"`
}

func init() {
	claude.secrets = claudeSecrets
	claude.command = claudeCommand
	claude.parse = claudeParse
	claude.kind = claudeKind
}

func claudeSecrets(row db.Provider) []string {
	var secrets []string

	if row.Token != nil {
		secrets = append(secrets, "CLAUDE_CODE_OAUTH_TOKEN="+*row.Token)
	}
	if row.ApiKey != nil {
		secrets = append(secrets, "ANTHROPIC_API_KEY="+*row.ApiKey)
	}

	return secrets
}

func claudeCommand(launch Launch) Command {
	servers, _ := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"zehin": map[string]any{
				"type":    "http",
				"url":     launch.Gateway,
				"headers": map[string]string{"Authorization": "Bearer " + launch.Token},
			},
		},
	})

	args := []string{
		"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--model", launch.Model, "--effort", launch.Effort,
		"--strict-mcp-config", "--mcp-config", string(servers),
		"--settings", `{"cleanupPeriodDays":3650}`,
	}

	if launch.Resume {
		args = append(args, "--resume", launch.Session)
	} else {
		args = append(args, "--session-id", launch.Session)
	}

	if launch.Shell {
		args = append(args, "--dangerously-skip-permissions", "--append-system-prompt", launch.System)
	} else {
		args = append(args, "--tools", "", "--permission-mode", "dontAsk", "--allowedTools", "mcp__zehin__*", "--system-prompt", launch.System)
	}

	return Command{Args: args, Env: []string{
		"CLAUDE_CONFIG_DIR=/state/claude",
		"CLAUDE_CODE_PROJECT_DIR_NAME=work",
		"DISABLE_UPDATES=1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"CLAUDE_CODE_DISABLE_ARTIFACT=1",
		"ENABLE_CLAUDEAI_MCP_SERVERS=false",
		"MCP_TOOL_TIMEOUT=600000",
	}}
}

func claudeParse(raw []byte) []Event {
	var line claudeLine
	if json.Unmarshal(raw, &line) != nil {
		return nil
	}

	switch line.Type {
	case "system":
		return claudeSystem(line)
	case "stream_event":
		return claudeStream(line)
	case "assistant", "user":
		return claudeBlocks(line)
	case "rate_limit_event":
		return claudeUsage(line.Limit)
	case "result":
		return []Event{{Done: claudeOutcome(line)}}
	}

	return nil
}

func claudeSystem(line claudeLine) []Event {
	if line.Subtype == "api_retry" && line.UsageLimit != nil {
		return claudeUsage(claudeLimit{Status: "rejected", ResetsAtAlt: line.UsageLimit.ResetsAtAlt, KindAlt: line.UsageLimit.KindAlt})
	}
	if line.Subtype != "init" {
		return nil
	}

	for _, server := range line.Servers {
		if server.Name == "zehin" && server.Status != "connected" {
			return []Event{{Done: &Outcome{Kind: Failed, Error: "Claude Code could not connect to the Zehin AI gateway."}}}
		}
	}

	return []Event{{Session: line.SessionID}}
}

func claudeStream(line claudeLine) []Event {
	if line.Parent != "" {
		return nil
	}

	switch {
	case line.Event.Type == "message_start":
		return []Event{{Reset: true}}
	case line.Event.Delta.Type == "text_delta":
		return []Event{{Text: line.Event.Delta.Text}}
	}

	return nil
}

func claudeBlocks(line claudeLine) []Event {
	var blocks []claudeBlock
	if json.Unmarshal(line.Message.Content, &blocks) != nil {
		return nil
	}

	var events []Event
	for _, block := range blocks {
		switch block.Type {
		case "tool_use":
			events = append(events, Event{Tool: &Call{ID: block.ID, Name: strings.TrimPrefix(block.Name, "mcp__zehin__"), Input: block.Input}})
		case "tool_result":
			events = append(events, Event{Tool: &Call{ID: block.ToolID, Output: claudeText(block.Content)}})
		}
	}

	return events
}

func claudeText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}

	var parts []struct {
		Text string `json:"text"`
	}
	json.Unmarshal(content, &parts)

	var joined strings.Builder
	for _, part := range parts {
		joined.WriteString(part.Text)
	}

	return joined.String()
}

func claudeUsage(limit claudeLimit) []Event {
	var event Event

	var resets *time.Time
	if seconds := cmp.Or(limit.ResetsAt, limit.ResetsAtAlt); seconds > 0 {
		at := time.Unix(int64(seconds), 0)
		resets = &at
	}

	if limit.Utilization != nil {
		kind := cmp.Or(limit.Kind, limit.KindAlt)
		event.Usage = []Window{{Name: cmp.Or(claudeWindows[kind], "Plan"), Used: *limit.Utilization * 100, ResetsAt: resets}}
	}
	if limit.Status == "rejected" {
		event.Limit = resets
		event.Limited = true
	}

	return []Event{event}
}

func claudeOutcome(line claudeLine) *Outcome {
	if !line.IsError && line.Subtype == "success" {
		return &Outcome{Text: line.Result}
	}

	problem := cmp.Or(line.Result, strings.Join(line.Errors, " "), "Claude Code ended the run with an error.")

	switch line.Status {
	case 401:
		return &Outcome{Kind: SignedOut, Error: problem}
	case 429:
		return &Outcome{Kind: Limited, Error: problem}
	}

	return &Outcome{Kind: claudeKind(problem), Error: problem}
}

func claudeKind(problem string) string {
	lower := strings.ToLower(problem)

	switch {
	case strings.Contains(lower, "authenticate") || strings.Contains(lower, "not logged in") || strings.Contains(lower, "/login"):
		return SignedOut
	case strings.Contains(lower, "limit"):
		return Limited
	}

	return Failed
}
