package core

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/auth"
	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
)

type Notifications struct {
	Requests bool `json:"requests" doc:"A request needs your answer"`
	Problems bool `json:"problems" doc:"A problem needs attention"`
	Resolved bool `json:"resolved" doc:"A thread is resolved"`
}

type Push struct {
	Key        string `json:"key" doc:"Public key of this server for Web Push"`
	Subscribed bool   `json:"subscribed" doc:"True when this device receives Web Push"`
}

type pushOutput struct {
	Body Push
}

type subscribeInput struct {
	Body struct {
		Endpoint string `json:"endpoint" format:"uri" maxLength:"2048"`
		P256dh   string `json:"p256dh" maxLength:"512"`
		Auth     string `json:"auth" maxLength:"512"`
	}
}

type notificationsInput struct {
	Project uuid.UUID `path:"project"`
	Body    Notifications
}

func (c *Core) registerNotifications(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-push",
		Method:      http.MethodGet,
		Path:        "/api/push",
		Summary:     "Get the Web Push key of the server and the state of this device",
	}, c.getPush)

	huma.Register(api, huma.Operation{
		OperationID:   "subscribe-push",
		Method:        http.MethodPut,
		Path:          "/api/push",
		Summary:       "Let this device receive Web Push",
		DefaultStatus: http.StatusNoContent,
	}, c.subscribe)

	huma.Register(api, huma.Operation{
		OperationID:   "unsubscribe-push",
		Method:        http.MethodDelete,
		Path:          "/api/push",
		Summary:       "Stop Web Push for this device",
		DefaultStatus: http.StatusNoContent,
	}, c.unsubscribe)

	huma.Register(api, huma.Operation{
		OperationID:   "set-project-notifications",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/notifications",
		Summary:       "Choose which events of a project alert the owner",
		DefaultStatus: http.StatusNoContent,
	}, c.setNotifications)
}

func (c *Core) getPush(ctx context.Context, _ *struct{}) (*pushOutput, error) {
	keys, err := c.vapid(ctx)
	if err != nil {
		return nil, err
	}

	subscribed, err := c.queries.HasPush(ctx, auth.Current(ctx))
	if err != nil {
		return nil, err
	}

	return &pushOutput{Body: Push{Key: keys.PublicKey, Subscribed: subscribed}}, nil
}

func (c *Core) subscribe(ctx context.Context, in *subscribeInput) (*struct{}, error) {
	err := c.queries.SavePush(ctx, db.SavePushParams{
		DeviceID: auth.Current(ctx),
		Endpoint: in.Body.Endpoint,
		P256dh:   in.Body.P256dh,
		Auth:     in.Body.Auth,
	})

	c.events.Changed("/api/push")
	return nil, err
}

func (c *Core) unsubscribe(ctx context.Context, _ *struct{}) (*struct{}, error) {
	err := c.queries.DeletePush(ctx, auth.Current(ctx))

	c.events.Changed("/api/push")
	return nil, err
}

func (c *Core) setNotifications(ctx context.Context, in *notificationsInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	err := c.queries.SetProjectNotifications(ctx, db.SetProjectNotificationsParams{
		ID:             in.Project,
		NotifyRequests: in.Body.Requests,
		NotifyProblems: in.Body.Problems,
		NotifyResolved: in.Body.Resolved,
	})
	if err != nil {
		return nil, err
	}

	c.events.Changed("/api/projects")
	return nil, nil
}

func (c *Core) notify(ctx context.Context, project uuid.UUID, event, title, link string) {
	row, err := c.queries.Project(ctx, project)
	if err != nil || row.ArchivedAt != nil {
		return
	}

	about := map[string]string{
		"request":  "A request needs your answer",
		"problem":  "A problem needs attention",
		"resolved": "A thread is resolved",
	}
	wanted := map[string]bool{"request": row.NotifyRequests, "problem": row.NotifyProblems, "resolved": row.NotifyResolved}

	if !wanted[event] {
		return
	}

	alert := events.Alert{Title: title, Body: row.Name + " · " + about[event], Link: link}

	c.events.Publish(alert)
	go c.push(alert)
}

func (c *Core) push(alert events.Alert) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	keys, err := c.vapid(ctx)
	if err != nil {
		slog.Error("the Web Push keys are not available", "error", err)
		return
	}

	subscriptions, err := c.queries.PushSubscriptions(ctx)
	if err != nil {
		return
	}

	message, _ := json.Marshal(alert)

	for _, subscription := range subscriptions {
		response, err := webpush.SendNotificationWithContext(ctx, message, &webpush.Subscription{
			Endpoint: subscription.Endpoint,
			Keys:     webpush.Keys{P256dh: subscription.P256dh, Auth: subscription.Auth},
		}, &webpush.Options{
			Subscriber:      c.config.URL,
			VAPIDPublicKey:  keys.PublicKey,
			VAPIDPrivateKey: keys.PrivateKey,
			TTL:             86400,
			Urgency:         webpush.UrgencyHigh,
		})
		if err != nil {
			slog.Warn("a Web Push was not sent", "error", err)
			continue
		}
		response.Body.Close()

		if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone {
			c.queries.DeletePushEndpoint(ctx, subscription.Endpoint)
		}
	}
}

func (c *Core) vapid(ctx context.Context) (db.Vapid, error) {
	keys, err := c.queries.Vapid(ctx)
	if !errors.Is(err, pgx.ErrNoRows) {
		return keys, err
	}

	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return keys, err
	}

	if err := c.queries.SaveVapid(ctx, db.SaveVapidParams{PublicKey: public, PrivateKey: private}); err != nil {
		return keys, err
	}

	return c.queries.Vapid(ctx)
}

func linkTo(conv conversation) string {
	if conv.thread != nil {
		return "/projects/" + conv.project.String() + "?thread=" + conv.thread.String()
	}

	return "/projects/" + conv.project.String()
}
