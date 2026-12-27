package core

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"github.com/azrila-com/zehin-ai/server/db"
)

type input struct {
	seq     int64
	message *db.Message
	notice  string
}

func unread(ctx context.Context, queries *db.Queries, conv conversation) ([]input, error) {
	messages, err := queries.UnreadMessages(ctx, db.UnreadMessagesParams{ProjectID: conv.project, ThreadID: conv.thread})
	if err != nil {
		return nil, err
	}

	notices, err := queries.UnreadNotices(ctx, db.UnreadNoticesParams{ProjectID: conv.project, ThreadID: conv.thread})
	if err != nil {
		return nil, err
	}

	inputs := make([]input, 0, len(messages)+len(notices))
	for _, message := range messages {
		inputs = append(inputs, input{seq: message.Seq, message: &message})
	}
	for _, notice := range notices {
		inputs = append(inputs, input{seq: notice.Seq, notice: notice.Body})
	}

	slices.SortFunc(inputs, func(a, b input) int { return int(a.seq - b.seq) })

	return inputs, nil
}

func (c *Core) knowledge(ctx context.Context, project db.Project) string {
	instructions, _ := c.queries.Instructions(ctx, project.ID)
	memories, _ := c.queries.Memories(ctx, project.ID)

	return knowledgeBlock(project.Goal, instructions, memories)
}

func (c *Core) system(who subject, knowledge string) string {
	if who.thread == nil {
		return fmt.Sprintf(coordinatorRole, who.project.Name) + knowledge
	}

	role := fmt.Sprintf(threadRole, who.project.Name)
	if who.thread.Environment {
		role += environmentRole
	}

	return role + "\n\n# Your assignment\n" + who.thread.Assignment + knowledge
}

func (c *Core) prompt(ctx context.Context, who subject, inputs []input, fresh bool) string {
	var text strings.Builder

	if fresh {
		text.WriteString(c.briefing(ctx, who))
	}

	text.WriteString("# New\n")
	for _, input := range inputs {
		if input.message == nil {
			fmt.Fprintf(&text, "\nNote from the server:\n%s\n", input.notice)
			continue
		}

		fmt.Fprintf(&text, "\nThe owner wrote (message %d):\n%s\n", input.seq, c.render(ctx, *input.message))
	}

	return text.String()
}

func (c *Core) render(ctx context.Context, message db.Message) string {
	var text strings.Builder
	text.WriteString(message.Body)

	if message.ReplyTo != nil {
		if original, err := c.queries.Message(ctx, *message.ReplyTo); err == nil {
			fmt.Fprintf(&text, "\n[In reply to message %d by the %s: %q]", original.Seq, original.Author, shorten(original.Body, 600))
		}
	}

	var quotes []Quote
	json.Unmarshal(message.Quotes, &quotes)
	for _, quote := range quotes {
		if quote.Note == "" {
			fmt.Fprintf(&text, "\n[Quote: %q]", quote.Text)
			continue
		}

		fmt.Fprintf(&text, "\n[Quote: %q. The owner's note on this part: %s]", quote.Text, quote.Note)
	}

	var mentions []Mention
	json.Unmarshal(message.Mentions, &mentions)
	for _, mention := range mentions {
		fmt.Fprintf(&text, "\n[The owner points at %s %q, id %s]", mention.Kind, mention.Label, mention.ID)
	}

	files, _ := c.queries.MessageFiles(ctx, []uuid.UUID{message.ID})
	for _, file := range files {
		place, _ := c.pathOf(ctx, file.ProjectID, file.ID)

		fmt.Fprintf(&text, "\n[Attached file %q, path %s, id %s, %s, %d bytes. Open it with read_file.]", file.Name, place, file.ID, file.MediaType, file.Size)
	}

	return text.String()
}

func (c *Core) briefing(ctx context.Context, who subject) string {
	var text strings.Builder

	recent, _ := c.queries.RecentMessages(ctx, db.RecentMessagesParams{ProjectID: who.conv.project, ThreadID: who.conv.thread, Limit: 400})
	if len(recent) == 0 {
		return ""
	}

	text.WriteString("# Briefing\nYou continue work that is already in progress. The server wrote this briefing from its own record. Older messages are available through read_history.\n")

	budget := recentBudget
	kept := 0
	for kept < len(recent) && budget-len(recent[kept].Body) > 0 {
		budget -= len(recent[kept].Body)
		kept++
	}

	text.WriteString("\n## Recent messages\n")
	for _, message := range slices.Backward(recent[:kept]) {
		if message.StepID == nil && message.Author == "owner" {
			continue
		}

		fmt.Fprintf(&text, "\n%s (message %d):\n%s\n", author(message.Author), message.Seq, c.render(ctx, message))
	}

	if who.thread == nil {
		text.WriteString("\n## Threads\n" + c.threadList(ctx, who.conv.project))
	}

	text.WriteString("\n## Open requests\n" + c.requestList(ctx, who.conv))
	text.WriteString("\n")

	return text.String()
}

func (c *Core) threadList(ctx context.Context, project uuid.UUID) string {
	rows, _ := c.queries.Threads(ctx, project)
	if len(rows) == 0 {
		return "- none\n"
	}

	var text strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&text, "- %q (id %s). Status: %s.", row.Thread.Name, row.Thread.ID, statusOf(row.Thread, row.Waiting, row.Working))

		if row.Thread.WaitingOn != nil {
			fmt.Fprintf(&text, " Waits for: %s.", *row.Thread.WaitingOn)
		}

		reports, _ := c.queries.ThreadReports(ctx, db.ThreadReportsParams{ThreadID: &row.Thread.ID, Limit: 1})
		if len(reports) > 0 {
			fmt.Fprintf(&text, " Latest report: %s", shorten(reports[0].Body, 1500))
		}

		text.WriteString("\n")
	}

	return text.String()
}

func (c *Core) requestList(ctx context.Context, conv conversation) string {
	open, _ := c.queries.OpenRequests(ctx, conv.project)

	var text strings.Builder
	for _, request := range open {
		if conv.thread != nil && (request.ThreadID == nil || *request.ThreadID != *conv.thread) {
			continue
		}

		fmt.Fprintf(&text, "- (id %s) %s. It waits for the owner's decision.\n", request.ID, request.Title)
	}

	if text.Len() == 0 {
		return "- none\n"
	}

	return text.String()
}

func author(role string) string {
	switch role {
	case "owner":
		return "The owner"
	case "coordinator":
		return "The coordinator"
	}

	return "The thread"
}

func statusOf(thread db.Thread, waiting, working bool) string {
	switch {
	case thread.ResolvedAt != nil:
		return "resolved"
	case waiting:
		return "waiting-on-you"
	case working:
		return "working"
	case thread.WaitingOn != nil:
		return "waiting-on-others"
	}

	return "idle"
}
