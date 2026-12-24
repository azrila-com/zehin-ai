package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"github.com/azrila-com/zehin-ai/server/db"
)

const cookieLife = 400 * 24 * time.Hour

type API struct {
	pool     *pgxpool.Pool
	queries  *db.Queries
	url      *url.URL
	cookie   string
	attempts *rate.Limiter
}

type setUpInput struct {
	UserAgent string `header:"User-Agent" hidden:"true"`
	Body      struct {
		Token    string `json:"token" minLength:"1" doc:"Token from the one-time setup link"`
		Password string `json:"password" minLength:"15" maxLength:"128"`
		TimeZone string `json:"timeZone,omitempty" doc:"Time zone of the device. Timed tasks use it." example:"Asia/Baku"`
	}
}

type signInInput struct {
	UserAgent string `header:"User-Agent" hidden:"true"`
	Body      struct {
		Password string `json:"password" minLength:"1" maxLength:"128"`
	}
}

type deviceInput struct {
	ID uuid.UUID `path:"id"`
}

type cookieOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type Session struct {
	Device Device `json:"device"`
	Wizard string `json:"wizard" enum:"providers,combinations,connectors,notifications,project,done" doc:"Step of the setup wizard that comes next"`

	TimeZone string `json:"timeZone" doc:"Time zone of the owner" example:"Asia/Baku"`
}

type sessionOutput struct {
	Body Session
}

type devicesOutput struct {
	Body []Device `nullable:"false"`
}

func New(pool *pgxpool.Pool, publicURL *url.URL) *API {
	cookie := "zehin_session"
	if publicURL.Scheme == "https" {
		cookie = "__Host-" + cookie
	}

	return &API{
		pool:     pool,
		queries:  db.New(pool),
		url:      publicURL,
		cookie:   cookie,
		attempts: rate.NewLimiter(rate.Every(10*time.Second), 5),
	}
}

func (a *API) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "set-up",
		Method:        http.MethodPost,
		Path:          "/api/setup",
		Summary:       "Set the owner password with the one-time setup link",
		DefaultStatus: http.StatusNoContent,
	}, a.setUp)

	huma.Register(api, huma.Operation{
		OperationID:   "sign-in",
		Method:        http.MethodPost,
		Path:          "/api/session",
		Summary:       "Sign in this device with the owner password",
		DefaultStatus: http.StatusNoContent,
	}, a.signIn)

	huma.Register(api, huma.Operation{
		OperationID: "get-session",
		Method:      http.MethodGet,
		Path:        "/api/session",
		Summary:     "Get the device that is signed in",
	}, a.session)

	huma.Register(api, huma.Operation{
		OperationID:   "sign-out",
		Method:        http.MethodDelete,
		Path:          "/api/session",
		Summary:       "Sign out this device",
		DefaultStatus: http.StatusNoContent,
	}, a.signOut)

	huma.Register(api, huma.Operation{
		OperationID: "list-devices",
		Method:      http.MethodGet,
		Path:        "/api/devices",
		Summary:     "List the signed-in devices",
	}, a.devices)

	huma.Register(api, huma.Operation{
		OperationID:   "sign-out-device",
		Method:        http.MethodDelete,
		Path:          "/api/devices/{id}",
		Summary:       "Sign out one device",
		DefaultStatus: http.StatusNoContent,
	}, a.signOutDevice)
}

func (a *API) SetupLink(ctx context.Context) (string, error) {
	exists, err := a.queries.OwnerExists(ctx)
	if err != nil || exists {
		return "", err
	}

	token := newToken()
	if err := a.queries.SaveSetupToken(ctx, hashToken(token)); err != nil {
		return "", err
	}

	link := a.url.JoinPath("setup")
	link.RawQuery = url.Values{"token": {token}}.Encode()

	return link.String(), nil
}

func (a *API) setUp(ctx context.Context, in *setUpInput) (*cookieOutput, error) {
	var out *cookieOutput

	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		queries := a.queries.WithTx(tx)

		used, err := queries.UseSetupToken(ctx, hashToken(in.Body.Token))
		if err != nil {
			return err
		}
		if used == 0 {
			return huma.Error403Forbidden("This setup link is not valid. A setup link works one time only.")
		}

		salt, hash := hashPassword(in.Body.Password)
		zone := in.Body.TimeZone
		if _, err := time.LoadLocation(zone); err != nil || zone == "" {
			zone = "UTC"
		}

		if err := queries.CreateOwner(ctx, db.CreateOwnerParams{PasswordSalt: salt, PasswordHash: hash, TimeZone: zone}); err != nil {
			return err
		}

		out, err = a.startSession(ctx, queries, in.UserAgent)
		return err
	})

	return out, err
}

func (a *API) signIn(ctx context.Context, in *signInInput) (*cookieOutput, error) {
	if !a.attempts.Allow() {
		return nil, huma.Error429TooManyRequests("Too many sign-in attempts. Wait a moment, then try again.")
	}

	owner, err := a.queries.Owner(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error409Conflict("This server has no owner yet. Open the setup link that the install command printed.")
	}
	if err != nil {
		return nil, err
	}

	if !passwordMatches(in.Body.Password, owner.PasswordSalt, owner.PasswordHash) {
		return nil, huma.Error401Unauthorized("Wrong password.")
	}

	return a.startSession(ctx, a.queries, in.UserAgent)
}

func (a *API) session(ctx context.Context, _ *struct{}) (*sessionOutput, error) {
	wizard, err := a.queries.Wizard(ctx)
	if err != nil {
		return nil, err
	}

	zone, err := a.queries.TimeZone(ctx)
	if err != nil {
		return nil, err
	}

	return &sessionOutput{Body: Session{Device: present(current(ctx), true), Wizard: wizard, TimeZone: zone}}, nil
}

func (a *API) signOut(ctx context.Context, _ *struct{}) (*cookieOutput, error) {
	if err := a.queries.DeleteDevice(ctx, current(ctx).ID); err != nil {
		return nil, err
	}

	return &cookieOutput{SetCookie: a.sessionCookie("", -1)}, nil
}

func (a *API) devices(ctx context.Context, _ *struct{}) (*devicesOutput, error) {
	rows, err := a.queries.Devices(ctx, current(ctx).ID)
	if err != nil {
		return nil, err
	}

	devices := make([]Device, len(rows))
	for i, row := range rows {
		devices[i] = present(row.Device, row.Current)
	}

	return &devicesOutput{Body: devices}, nil
}

func (a *API) signOutDevice(ctx context.Context, in *deviceInput) (*struct{}, error) {
	return nil, a.queries.DeleteDevice(ctx, in.ID)
}

func (a *API) startSession(ctx context.Context, queries *db.Queries, userAgent string) (*cookieOutput, error) {
	token := newToken()

	err := queries.CreateDevice(ctx, db.CreateDeviceParams{TokenHash: hashToken(token), UserAgent: userAgent})
	if err != nil {
		return nil, err
	}

	return &cookieOutput{SetCookie: a.sessionCookie(token, int(cookieLife.Seconds()))}, nil
}

func (a *API) sessionCookie(token string, maxAge int) http.Cookie {
	return http.Cookie{
		Name:     a.cookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.url.Scheme == "https",
		SameSite: http.SameSiteStrictMode,
	}
}
