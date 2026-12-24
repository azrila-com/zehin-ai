package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/azrila-com/zehin-ai/server/auth"
	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/core"
	"github.com/azrila-com/zehin-ai/server/events"
	"github.com/azrila-com/zehin-ai/server/providers"
	"github.com/azrila-com/zehin-ai/server/updates"
	"github.com/azrila-com/zehin-ai/web"
)

const contentPolicy = "default-src 'self'; connect-src 'self' ipc: http://ipc.localhost; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
	"frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

func init() {
	huma.NewErrorWithContext = func(ctx huma.Context, status int, message string, errs ...error) huma.StatusError {
		if status >= http.StatusInternalServerError {
			slog.ErrorContext(ctx.Context(), "request failed", "operation", ctx.Operation().OperationID, "error", errors.Join(errs...))
			return huma.NewError(status, "The server could not complete the request.")
		}

		for _, err := range errs {
			if detail, ok := err.(*huma.ErrorDetail); ok {
				detail.Value = nil
			}
		}

		return huma.NewError(status, message, errs...)
	}
}

type app struct {
	api      huma.API
	public   http.Handler
	internal http.Handler
	resume   func(ctx context.Context) error
}

func routes(config config, pool *pgxpool.Pool) (app, error) {
	mux := http.NewServeMux()

	settings := huma.DefaultConfig("Zehin AI", version)
	settings.OpenAPIPath, settings.DocsPath, settings.SchemasPath = "", "", ""
	settings.CreateHooks = nil

	containers, err := box.New(config.network)
	if err != nil {
		return app{}, err
	}

	api := humago.New(mux, settings)
	bus := events.New()
	owner := auth.New(pool, config.url)
	clis := providers.New(pool, bus, containers, config.data, config.runImage)

	work := core.New(pool, bus, clis, containers, core.Config{
		URL:      config.url.String(),
		Data:     config.data,
		RunImage: config.runImage,
		EnvImage: config.envImage,
		Gateway:  config.gateway,

		Runtime:       config.runtime,
		OpenNetwork:   config.network,
		ClosedNetwork: config.closedNetwork,
	})

	startCommands(containers, config.envImage)

	owner.Register(api)
	bus.Register(api)
	clis.Register(api)
	clis.Mount(mux)
	work.Register(api)
	work.Mount(mux)
	updates.New(version, config.url.String()).Register(api)

	mux.Handle("/api/", http.NotFoundHandler())
	mux.Handle("/", webFiles())

	return app{
		api:      api,
		public:   http.NewCrossOriginProtection().Handler(headers(config.url.Scheme == "https", owner.Guard(mux))),
		internal: work.Internal(),
		resume:   work.Resume,
	}, nil
}

func headers(secure bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")

		if secure {
			w.Header().Set("Strict-Transport-Security", "max-age=63072000")
		}

		next.ServeHTTP(w, r)
	})
}

func webFiles() http.Handler {
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		panic(err)
	}

	files := http.FileServerFS(dist)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Cache-Control", "no-cache")

		if _, err := fs.Stat(dist, strings.TrimPrefix(r.URL.Path, "/")); err != nil {
			http.ServeFileFS(w, r, dist, "index.html")
			return
		}

		files.ServeHTTP(w, r)
	})
}
