package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
)

type Quote struct {
	Message uuid.UUID `json:"message"`
	Text    string    `json:"text" doc:"The selected part of the message"`
	Note    string    `json:"note" doc:"What the owner says about this part"`
}

type Mention struct {
	Kind  string `json:"kind" enum:"connector,item,thread,file,folder"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Message struct {
	ID       uuid.UUID  `json:"id"`
	Seq      int64      `json:"seq"`
	Thread   *uuid.UUID `json:"thread"`
	Author   string     `json:"author" enum:"owner,coordinator,thread"`
	Body     string     `json:"body"`
	ReplyTo  *uuid.UUID `json:"replyTo"`
	Step     *uuid.UUID `json:"step" doc:"Step that wrote the message. For a message of the owner, the step that read it."`
	Quotes   []Quote    `json:"quotes" nullable:"false"`
	Mentions []Mention  `json:"mentions" nullable:"false"`
	Files    []File     `json:"files" nullable:"false"`
	Queued   bool       `json:"queued" doc:"True until a step reads the message"`
	At       time.Time  `json:"at"`
}

type Note struct {
	ID   uuid.UUID `json:"id"`
	Seq  int64     `json:"seq"`
	Kind string    `json:"kind" enum:"goal,instruction,memory,status"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
}

type Chat struct {
	Messages []Message `json:"messages" nullable:"false"`
	Steps    []Step    `json:"steps" nullable:"false" doc:"Steps of the coordinator"`
	Threads  []Thread  `json:"threads" nullable:"false"`
	Requests []Request `json:"requests" nullable:"false" doc:"Requests of the project, with the ones of its threads"`
	Notes    []Note    `json:"notes" nullable:"false" doc:"One line for each goal, instruction or memory entry that the coordinator saved"`

	Draft events.Draft `json:"draft" doc:"Unsent text of the message box"`
}

type chatOutput struct {
	Body Chat
}

type sendMessageInput struct {
	Project uuid.UUID `path:"project"`
	Message uuid.UUID `path:"message" doc:"Identifier that the client chooses. A repeated request stores nothing twice."`
	Body    struct {
		Thread   *uuid.UUID `json:"thread,omitempty" doc:"Thread that receives the message. Without it, the message goes to the coordinator."`
		Body     string     `json:"body" maxLength:"100000" doc:"Text of the message. It can be empty when the message has quotes."`
		ReplyTo  *uuid.UUID `json:"replyTo,omitempty"`
		Quotes   []Quote    `json:"quotes,omitempty" maxItems:"50"`
		Mentions []Mention  `json:"mentions,omitempty" maxItems:"50"`
	}
}

type editMessageInput struct {
	Project uuid.UUID `path:"project"`
	Message uuid.UUID `path:"message"`
	Body    struct {
		Body string `json:"body" minLength:"1" maxLength:"100000"`
	}
}

type messageID struct {
	Project uuid.UUID `path:"project"`
	Message uuid.UUID `path:"message"`
}

var errAlreadyRead = huma.Error409Conflict("This message was already read. Send a new message with your correction.")

func (c *Core) registerChat(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-chat",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/chat",
		Summary:     "Get the main conversation of a project",
	}, c.getChat)

	huma.Register(api, huma.Operation{
		OperationID:   "send-message",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/messages/{message}",
		Summary:       "Send a message to the coordinator or to a thread",
		DefaultStatus: http.StatusNoContent,
	}, c.sendMessage)

	huma.Register(api, huma.Operation{
		OperationID:   "edit-message",
		Method:        http.MethodPatch,
		Path:          "/api/projects/{project}/messages/{message}",
		Summary:       "Edit a queued message before a step reads it",
		DefaultStatus: http.StatusNoContent,
	}, c.editMessage)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-message",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}/messages/{message}",
		Summary:       "Delete a queued message before a step reads it",
		DefaultStatus: http.StatusNoContent,
	}, c.deleteMessage)
}

func (c *Core) getChat(ctx context.Context, in *projectID) (*chatOutput, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	messages, err := c.queries.ChatMessages(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	steps, err := c.queries.ChatSteps(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	requests, err := c.queries.ProjectRequests(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	notes, err := c.queries.Notes(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	threads, err := c.threads(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	shown, err := c.presentMessages(ctx, messages)
	if err != nil {
		return nil, err
	}

	draft, err := c.draft(ctx, conversation{project: in.Project})
	if err != nil {
		return nil, err
	}

	chat := Chat{
		Messages: shown,
		Steps:    c.presentSteps(steps),
		Threads:  threads,
		Requests: presentRequests(requests),
		Notes:    make([]Note, len(notes)),
		Draft:    draft,
	}

	for i, note := range notes {
		chat.Notes[i] = Note{ID: note.ID, Seq: note.Seq, Kind: note.Kind, Body: note.Body, At: note.CreatedAt}
	}

	return &chatOutput{Body: chat}, nil
}

func (c *Core) sendMessage(ctx context.Context, in *sendMessageInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	if strings.TrimSpace(in.Body.Body) == "" && len(in.Body.Quotes) == 0 {
		return nil, huma.Error422UnprocessableEntity("Write a message.")
	}

	conv := conversation{project: in.Project, thread: in.Body.Thread}

	var thread db.Thread
	if conv.thread != nil {
		found, err := c.thread(ctx, in.Project, *conv.thread)
		if err != nil {
			return nil, err
		}
		thread = found
	}

	quotes, _ := json.Marshal(append([]Quote{}, in.Body.Quotes...))
	mentions, _ := json.Marshal(append([]Mention{}, in.Body.Mentions...))

	stored, err := c.queries.SaveMessage(ctx, db.SaveMessageParams{
		ID:        in.Message,
		ProjectID: in.Project,
		ThreadID:  conv.thread,
		Author:    "owner",
		Body:      in.Body.Body,
		ReplyTo:   in.Body.ReplyTo,
		Quotes:    quotes,
		Mentions:  mentions,
	})
	if err != nil || stored == 0 {
		return nil, err
	}

	if conv.thread != nil {
		message, err := c.queries.Message(ctx, in.Message)
		if err != nil {
			return nil, err
		}

		c.leaveAbout(ctx, thread, fmt.Sprintf("The owner wrote to thread %s directly:\n%s", quoted(thread), c.render(ctx, message)))
	}

	c.changed(conv)
	c.wake(conv)

	return nil, nil
}

func (c *Core) editMessage(ctx context.Context, in *editMessageInput) (*struct{}, error) {
	message, err := c.queries.Message(ctx, in.Message)
	if err != nil || message.ProjectID != in.Project {
		return nil, huma.Error404NotFound("This message does not exist.")
	}

	edited, err := c.queries.EditQueuedMessage(ctx, db.EditQueuedMessageParams{ID: in.Message, Body: in.Body.Body})
	if err != nil {
		return nil, err
	}
	if edited == 0 {
		return nil, errAlreadyRead
	}

	c.changed(conversation{project: in.Project, thread: message.ThreadID})
	return nil, nil
}

func (c *Core) deleteMessage(ctx context.Context, in *messageID) (*struct{}, error) {
	message, err := c.queries.Message(ctx, in.Message)
	if err != nil || message.ProjectID != in.Project {
		return nil, huma.Error404NotFound("This message does not exist.")
	}

	deleted, err := c.queries.DeleteQueuedMessage(ctx, in.Message)
	if err != nil {
		return nil, err
	}
	if deleted == 0 {
		return nil, errAlreadyRead
	}

	c.changed(conversation{project: in.Project, thread: message.ThreadID})
	return nil, nil
}

func (c *Core) presentMessages(ctx context.Context, rows []db.Message) ([]Message, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}

	attached, err := c.queries.MessageFiles(ctx, ids)
	if err != nil {
		return nil, err
	}

	files := map[uuid.UUID][]File{}
	for _, file := range attached {
		files[*file.MessageID] = append(files[*file.MessageID], presentFile(file))
	}

	messages := make([]Message, len(rows))

	for i, row := range rows {
		message := Message{
			ID:      row.ID,
			Seq:     row.Seq,
			Thread:  row.ThreadID,
			Author:  row.Author,
			Body:    row.Body,
			ReplyTo: row.ReplyTo,
			Step:    row.StepID,
			Files:   append([]File{}, files[row.ID]...),
			Queued:  row.Author == "owner" && row.StepID == nil,
			At:      row.CreatedAt,
		}

		json.Unmarshal(row.Quotes, &message.Quotes)
		json.Unmarshal(row.Mentions, &message.Mentions)

		messages[i] = message
	}

	return messages, nil
}
