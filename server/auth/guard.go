package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/db"
)

type deviceKey struct{}

var errNoSession = errors.New("no session")

var public = map[string]bool{
	"POST /api/setup":   true,
	"POST /api/session": true,
}

func (a *API) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || public[r.Method+" "+r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}

		device, err := a.device(w, r)
		if errors.Is(err, errNoSession) {
			problem(w, http.StatusUnauthorized, "Sign in to continue.")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "session check failed", "error", err)
			problem(w, http.StatusInternalServerError, "The server could not check the session.")
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), deviceKey{}, device)))
	})
}

func (a *API) device(w http.ResponseWriter, r *http.Request) (db.Device, error) {
	cookie, err := r.Cookie(a.cookie)
	if err != nil {
		return db.Device{}, errNoSession
	}

	device, err := a.queries.DeviceByToken(r.Context(), hashToken(cookie.Value))
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Device{}, errNoSession
	}
	if err != nil {
		return db.Device{}, err
	}

	if time.Since(device.LastSeenAt) < time.Minute {
		return device, nil
	}

	renewed := a.sessionCookie(cookie.Value, int(cookieLife.Seconds()))
	http.SetCookie(w, &renewed)

	return device, a.queries.TouchDevice(r.Context(), device.ID)
}

func current(ctx context.Context) db.Device {
	return ctx.Value(deviceKey{}).(db.Device)
}

func Current(ctx context.Context) uuid.UUID {
	return current(ctx).ID
}

func problem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)

	json.NewEncoder(w).Encode(huma.ErrorModel{
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
	})
}
