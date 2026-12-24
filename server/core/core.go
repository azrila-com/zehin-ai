package core

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"os/exec"
	"sync"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
	"github.com/azrila-com/zehin-ai/server/providers"
)

type Config struct {
	URL           string
	Data          string
	RunImage      string
	EnvImage      string
	Gateway       string
	Runtime       string
	OpenNetwork   string
	ClosedNetwork string
}

type Core struct {
	pool      *pgxpool.Pool
	queries   *db.Queries
	events    *events.Bus
	providers *providers.API
	box       *box.Box
	config    Config
	git       string

	runs     sync.Map
	live     sync.Map
	links    links
	builders builders
	mirrors  mirrors
}

type projectID struct {
	Project uuid.UUID `path:"project"`
}

func New(pool *pgxpool.Pool, bus *events.Bus, clis *providers.API, containers *box.Box, config Config) *Core {
	git, _ := exec.LookPath("git")

	return &Core{pool: pool, queries: db.New(pool), events: bus, providers: clis, box: containers, config: config, git: git}
}

func (c *Core) Register(api huma.API) {
	c.registerProjects(api)
	c.registerChat(api)
	c.registerThreads(api)
	c.registerRequests(api)
	c.registerKnowledge(api)
	c.registerFiles(api)
	c.registerConnections(api)
	c.registerAccess(api)
	c.registerMentions(api)
	c.registerTasks(api)
	c.registerManage(api)
	c.registerNotifications(api)
	c.registerEnvironments(api)
}

func (c *Core) Mount(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/projects/{project}/files/{file}", c.upload)
	mux.HandleFunc("GET /api/projects/{project}/files/{file}/content", c.download)
	mux.HandleFunc("POST /hooks/{account}", c.receive)
}

func (c *Core) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", c.gateway())
	mux.HandleFunc("/git/{thread}/", c.serveGit)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect || r.URL.IsAbs() {
			c.egress(w, r)
			return
		}

		mux.ServeHTTP(w, r)
	})
}

func (c *Core) Resume(ctx context.Context) error {
	go c.schedule(ctx)

	return errors.Join(c.recover(ctx), c.settleChosen(ctx), c.wakeAll(ctx))
}

func (c *Core) project(ctx context.Context, id uuid.UUID) (db.Project, error) {
	project, err := c.queries.Project(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return project, huma.Error404NotFound("This project does not exist.")
	}

	return project, err
}

func (c *Core) combination(ctx context.Context, id uuid.UUID) (db.Combination, error) {
	combination, err := c.queries.Combination(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return combination, huma.Error422UnprocessableEntity("Choose a saved model combination.")
	}

	return combination, err
}

func path(project uuid.UUID, rest string) string {
	return "/api/projects/" + project.String() + rest
}

func newToken() string {
	secret := make([]byte, 32)
	rand.Read(secret)

	return base64.RawURLEncoding.EncodeToString(secret)
}
