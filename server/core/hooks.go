package core

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"uuid"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/server/db"
)

const maxDelivery = 5 << 20

func (c *Core) receive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(r.PathValue("account"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	account, err := c.queries.Account(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	connector, known := connectors.Find(account.Connector)
	if !known || connector.Events == nil {
		http.NotFound(w, r)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDelivery))
	if err != nil {
		http.Error(w, "The delivery is too large.", http.StatusRequestEntityTooLarge)
		return
	}

	if err := connector.Events.Verify(account.Secret, r.Header, body); err != nil {
		http.Error(w, "The signature of the delivery is not valid.", http.StatusUnauthorized)
		return
	}

	event, err := connector.Events.Read(r.Header, body)
	if err != nil {
		http.Error(w, "The server could not read the delivery.", http.StatusBadRequest)
		return
	}

	c.queries.MarkDelivered(ctx, account.ID)
	c.events.Changed("/api/accounts")

	fresh, err := c.queries.SaveDelivery(ctx, db.SaveDeliveryParams{AccountID: account.ID, Delivery: event.ID})
	if err != nil {
		http.Error(w, "The server could not save the delivery.", http.StatusInternalServerError)
		return
	}

	own := account.Identity != "" && strings.EqualFold(event.Actor, account.Identity)
	if fresh == 1 && !event.Ignore && !own {
		c.react(r, connector, account, event)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (c *Core) react(r *http.Request, connector *connectors.Connector, account db.Account, event connectors.Event) {
	ctx := r.Context()

	tasks, err := c.queries.EventTasks(ctx, db.EventTasksParams{AccountID: account.ID, Connector: &connector.Name})
	if err != nil {
		return
	}

	for _, task := range tasks {
		if len(task.Events) > 0 && !slices.Contains(task.Events, event.Kind) {
			continue
		}

		if connector.Resource != nil && event.Resource != "" {
			selected, _ := c.queries.ProjectResources(ctx, task.ProjectID)
			if len(missing(selected, account.ID, []string{event.Resource})) > 0 {
				continue
			}
		}

		cause := fmt.Sprintf("%s sent the event %q through the account %q.\n%s", connector.Label, event.Kind, account.Name, event.Summary)

		c.queries.MarkTaskRun(ctx, task.ID)
		c.tell(ctx, conversation{project: task.ProjectID}, announce(task, cause))
		c.events.Changed(path(task.ProjectID, "/tasks"))
	}
}
