package providers

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/azrila-com/zehin-ai/server/db"
)

const codexConfig = `approval_policy = "never"
sandbox_mode = %q
web_search = "disabled"
check_for_update_on_startup = false
developer_instructions = %s

[analytics]
enabled = false

[feedback]
enabled = false

[features]
shell_tool = %t
view_image = %t
apps = false
plugins = false

[agents]
enabled = false

[mcp_servers.zehin]
url = %q
bearer_token_env_var = "ZEHIN_GATEWAY_TOKEN"
required = true
default_tools_approval_mode = "approve"
startup_timeout_sec = 30
tool_timeout_sec = 600
`

type codexLine struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`

	Error struct {
		Message string `json:"message"`
	} `json:"error"`

	Item struct {
		ID        string          `json:"id"`
		Type      string          `json:"type"`
		Text      string          `json:"text"`
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
		Command   string          `json:"command"`
		Output    string          `json:"aggregated_output"`

		Result *struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`

		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"item"`
}

type codexWindow struct {
	Used     float64 `json:"used_percent"`
	Minutes  int64   `json:"window_minutes"`
	ResetsAt int64   `json:"resets_at"`
}

type codexRecord struct {
	Payload struct {
		Type   string `json:"type"`
		Limits *struct {
			Primary   *codexWindow `json:"primary"`
			Secondary *codexWindow `json:"secondary"`
		} `json:"rate_limits"`
	} `json:"payload"`
}

func init() {
	codex.secrets = codexSecrets
	codex.prepare = codexPrepare
	codex.command = codexCommand
	codex.parse = codexParse
	codex.kind = codexKind
	codex.after = codexAfter
}

func codexSecrets(row db.Provider) []string {
	if row.ApiKey == nil {
		return nil
	}

	return []string{"CODEX_API_KEY=" + *row.ApiKey}
}

func codexPrepare(state string, launch Launch, shared bool) error {
	home := filepath.Join(state, "codex")

	sandbox := "read-only"
	if launch.Shell {
		sandbox = "danger-full-access"
	}

	instructions, _ := json.Marshal(launch.System)
	config := fmt.Sprintf(codexConfig, sandbox, instructions, launch.Shell, launch.Shell, launch.Gateway)

	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o644); err != nil {
		return err
	}

	link := filepath.Join(home, "auth.json")
	os.Remove(link)

	if !shared {
		return nil
	}

	return os.Symlink(signInFolder+"/codex/auth.json", link)
}

func codexCommand(launch Launch) Command {
	args := []string{"exec", "--json", "--skip-git-repo-check", "--model", launch.Model, "--effort", launch.Effort}

	if launch.Shell {
		args = append(args, "--dangerously-bypass-approvals-and-sandbox")
	}
	if launch.Resume {
		args = append(args, "resume", launch.Session)
	}

	return Command{
		Args: append(args, "-"),
		Env:  []string{"CODEX_HOME=/state/codex", "ZEHIN_GATEWAY_TOKEN=" + launch.Token},
	}
}

func codexParse(raw []byte) []Event {
	var line codexLine
	if json.Unmarshal(raw, &line) != nil {
		return nil
	}

	item := line.Item

	switch {
	case line.Type == "thread.started":
		return []Event{{Session: line.ThreadID}}

	case line.Type == "turn.completed":
		return []Event{{Done: &Outcome{}}}

	case line.Type == "turn.failed":
		return []Event{{Done: &Outcome{Kind: codexKind(line.Error.Message), Error: line.Error.Message}}}

	case line.Type == "item.completed" && item.Type == "agent_message":
		return []Event{{Reset: true}, {Text: item.Text}}

	case line.Type == "item.started" && item.Type == "mcp_tool_call":
		return []Event{{Tool: &Call{ID: item.ID, Name: item.Tool, Input: item.Arguments}}}

	case line.Type == "item.started" && item.Type == "command_execution":
		command, _ := json.Marshal(map[string]string{"command": item.Command})
		return []Event{{Tool: &Call{ID: item.ID, Name: "shell", Input: command}}}

	case line.Type == "item.completed" && item.Type == "mcp_tool_call":
		return []Event{{Tool: &Call{ID: item.ID, Output: codexResult(line)}}}

	case line.Type == "item.completed" && item.Type == "command_execution":
		return []Event{{Tool: &Call{ID: item.ID, Output: item.Output}}}
	}

	return nil
}

func codexResult(line codexLine) string {
	if line.Item.Error != nil {
		return line.Item.Error.Message
	}
	if line.Item.Result == nil {
		return ""
	}

	var text strings.Builder
	for _, part := range line.Item.Result.Content {
		text.WriteString(part.Text)
	}

	return text.String()
}

func codexKind(problem string) string {
	lower := strings.ToLower(problem)

	switch {
	case strings.Contains(lower, "usage limit"):
		return Limited
	case strings.Contains(lower, "not logged in") || strings.Contains(lower, "sign in again") || strings.Contains(lower, "401"):
		return SignedOut
	}

	return Failed
}

func codexAfter(state, session string) []Event {
	rollouts, _ := filepath.Glob(filepath.Join(state, "codex", "sessions", "*", "*", "*", "rollout-*-"+session+".jsonl"))
	if len(rollouts) == 0 {
		return nil
	}

	rollout, err := os.Open(rollouts[0])
	if err != nil {
		return nil
	}
	defer rollout.Close()

	var last codexRecord

	lines := bufio.NewScanner(rollout)
	lines.Buffer(make([]byte, 64*1024), 32<<20)

	for lines.Scan() {
		if !bytes.Contains(lines.Bytes(), []byte(`"token_count"`)) {
			continue
		}

		var record codexRecord
		if json.Unmarshal(lines.Bytes(), &record) == nil && record.Payload.Limits != nil {
			last = record
		}
	}

	if last.Payload.Limits == nil {
		return nil
	}

	var event Event
	for _, window := range []*codexWindow{last.Payload.Limits.Primary, last.Payload.Limits.Secondary} {
		if window == nil {
			continue
		}

		var resets *time.Time
		if window.ResetsAt > 0 {
			at := time.Unix(window.ResetsAt, 0)
			resets = &at
		}

		event.Usage = append(event.Usage, Window{Name: span(window.Minutes), Used: window.Used, ResetsAt: resets})

		if window.Used >= 100 && resets != nil && (event.Limit == nil || resets.After(*event.Limit)) {
			event.Limited = true
			event.Limit = resets
		}
	}

	return []Event{event}
}

func span(minutes int64) string {
	switch {
	case minutes <= 0:
		return "Plan"
	case minutes%1440 == 0:
		return fmt.Sprintf("%d days", minutes/1440)
	case minutes%60 == 0:
		return fmt.Sprintf("%d hours", minutes/60)
	}

	return fmt.Sprintf("%d minutes", minutes)
}
