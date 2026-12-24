package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/azrila-com/zehin-ai/server/auth"
	"github.com/azrila-com/zehin-ai/server/db"
)

var version = "dev"

type config struct {
	url          *url.URL
	addr         string
	internalAddr string
	databaseURL  string
	data         string
	runImage     string
	envImage     string
	gateway      string
	network      string

	runtime       string
	closedNetwork string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:]); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	command := "serve"
	if len(args) > 0 {
		command = args[0]
	}

	switch command {
	case "serve":
		return serve(ctx)
	case "setup-link":
		return setupLink(ctx)
	case "openapi":
		return openAPI()
	default:
		return fmt.Errorf("unknown command %q: use serve, setup-link or openapi", command)
	}
}

func serve(ctx context.Context) error {
	config, err := loadConfig()
	if err != nil {
		return err
	}

	pool, err := db.Open(ctx, config.databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	app, err := routes(config, pool)
	if err != nil {
		return err
	}

	if err := app.resume(ctx); err != nil {
		return err
	}

	public := &http.Server{Addr: config.addr, Handler: app.public, ReadHeaderTimeout: 10 * time.Second}
	internal := &http.Server{Addr: config.internalAddr, Handler: app.internal, ReadHeaderTimeout: 10 * time.Second}

	go func() {
		<-ctx.Done()

		grace, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		public.Shutdown(grace)
		internal.Shutdown(grace)
	}()

	slog.Info("Zehin AI is running", "version", version, "addr", config.addr, "url", config.url.String())

	failed := make(chan error, 2)
	go func() { failed <- public.ListenAndServe() }()
	go func() { failed <- internal.ListenAndServe() }()

	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

func setupLink(ctx context.Context) error {
	config, err := loadConfig()
	if err != nil {
		return err
	}

	pool, err := db.Open(ctx, config.databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	link, err := auth.New(pool, config.url).SetupLink(ctx)
	if err != nil {
		return err
	}

	if link == "" {
		fmt.Fprintln(os.Stderr, "This server already has an owner.")
		return nil
	}

	fmt.Println(link)
	return nil
}

func openAPI() error {
	app, err := routes(config{url: &url.URL{}}, nil)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")

	return encoder.Encode(app.api.OpenAPI())
}

func loadConfig() (config, error) {
	publicURL, err := url.Parse(os.Getenv("ZEHIN_URL"))
	if err != nil || publicURL.Host == "" {
		return config{}, errors.New("set ZEHIN_URL to the public address of this server, for example https://zehin.example.com")
	}

	databaseURL := os.Getenv("ZEHIN_DATABASE_URL")
	if databaseURL == "" {
		return config{}, errors.New("set ZEHIN_DATABASE_URL to the PostgreSQL connection string")
	}

	data := os.Getenv("ZEHIN_DATA")
	if !filepath.IsAbs(data) {
		return config{}, errors.New("set ZEHIN_DATA to the full path of the data folder. Docker must see the folder at the same path")
	}

	runImage := os.Getenv("ZEHIN_RUN_IMAGE")
	if runImage == "" {
		return config{}, errors.New("set ZEHIN_RUN_IMAGE to the Docker image that runs the provider CLIs")
	}

	envImage := os.Getenv("ZEHIN_ENV_IMAGE")
	if envImage == "" {
		return config{}, errors.New("set ZEHIN_ENV_IMAGE to the Docker image of thread environments")
	}

	gateway := os.Getenv("ZEHIN_GATEWAY_URL")
	if gateway == "" {
		return config{}, errors.New("set ZEHIN_GATEWAY_URL to the address at which containers reach the internal port of this server")
	}

	return config{
		url:          publicURL,
		addr:         cmp.Or(os.Getenv("ZEHIN_ADDR"), ":8080"),
		internalAddr: cmp.Or(os.Getenv("ZEHIN_INTERNAL_ADDR"), ":8081"),
		databaseURL:  databaseURL,
		data:         data,
		runImage:     runImage,
		envImage:     envImage,
		gateway:      gateway,
		network:      os.Getenv("ZEHIN_NETWORK"),

		runtime:       cmp.Or(os.Getenv("ZEHIN_ENV_RUNTIME"), "sysbox-runc"),
		closedNetwork: os.Getenv("ZEHIN_CLOSED_NETWORK"),
	}, nil
}
