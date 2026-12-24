package events

import (
	"context"
	"net/http"
	"sync"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
)

type Changed struct {
	Resource string `json:"resource" doc:"API path of the resource that changed" example:"/api/projects"`
}

type Output struct {
	Step  uuid.UUID `json:"step"`
	Text  string    `json:"text" doc:"Text that the running step wrote since the last event"`
	Reset bool      `json:"reset" doc:"True when the step starts a new answer. The client drops the earlier text."`
}

type Alert struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link" doc:"Path in the app that the alert leads to"`
}

type Bus struct {
	mu        sync.Mutex
	listeners map[chan any]struct{}
}

func New() *Bus {
	return &Bus{listeners: map[chan any]struct{}{}}
}

func (b *Bus) Changed(resource string) {
	b.Publish(Changed{Resource: resource})
}

func (b *Bus) Publish(event any) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for listener := range b.listeners {
		select {
		case listener <- event:
		default:
			delete(b.listeners, listener)
			close(listener)
		}
	}
}

func (b *Bus) Register(api huma.API) {
	sse.Register(api, huma.Operation{
		OperationID: "listen",
		Method:      http.MethodGet,
		Path:        "/api/events",
		Summary:     "Follow changes on the server",
	}, map[string]any{
		"changed": Changed{},
		"output":  Output{},
		"alert":   Alert{},
	}, b.stream)
}

func (b *Bus) stream(ctx context.Context, _ *struct{}, send sse.Sender) {
	events := b.listen()
	defer b.leave(events)

	alive := time.NewTicker(25 * time.Second)
	defer alive.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-alive.C:
			if send.Comment("alive") != nil {
				return
			}
		case event, open := <-events:
			if !open || send.Data(event) != nil {
				return
			}
		}
	}
}

func (b *Bus) listen() chan any {
	listener := make(chan any, 256)

	b.mu.Lock()
	b.listeners[listener] = struct{}{}
	b.mu.Unlock()

	return listener
}

func (b *Bus) leave(listener chan any) {
	b.mu.Lock()
	delete(b.listeners, listener)
	b.mu.Unlock()
}
