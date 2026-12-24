package updates

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/azrila-com/zehin-ai/connectors"
)

const (
	repository = "azrila-com/zehin-ai"
	download   = "https://github.com/" + repository + "/releases/latest/download"
)

type Release struct {
	_ struct{} `nullable:"true"`

	Version string `json:"version"`
	Notes   string `json:"notes" doc:"Web page that describes the release"`
}

type Versions struct {
	Version string   `json:"version" doc:"Version that this server runs"`
	Latest  *Release `json:"latest" doc:"Newest release. Null when the server could not find it."`
	Command string   `json:"command" doc:"Command that updates the server"`
	Desktop string   `json:"desktop" doc:"Command that installs or updates the desktop app on a Mac"`
}

type versionsOutput struct {
	Body Versions
}

type API struct {
	version string
	address string

	mu      sync.Mutex
	latest  *Release
	checked time.Time
}

func New(version, address string) *API {
	return &API{version: version, address: address}
}

func (a *API) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-version",
		Method:      http.MethodGet,
		Path:        "/api/version",
		Summary:     "Read the version of this server and the newest release",
	}, a.read)
}

func (a *API) read(ctx context.Context, _ *struct{}) (*versionsOutput, error) {
	return &versionsOutput{Body: Versions{
		Version: a.version,
		Latest:  a.newest(ctx),
		Command: "curl -fsSL " + download + "/install.sh | sudo bash",
		Desktop: "curl -fsSL " + download + "/desktop.sh | bash -s -- " + a.address,
	}}, nil
}

func (a *API) newest(ctx context.Context) *Release {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.version == "dev" || time.Since(a.checked) < time.Hour {
		return a.latest
	}

	a.checked = time.Now()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	var release struct {
		Tag  string `json:"tag_name"`
		Page string `json:"html_url"`
	}

	header := http.Header{"Accept": {"application/vnd.github+json"}, "X-Github-Api-Version": {"2022-11-28"}}
	if err := connectors.Fetch(ctx, "https://api.github.com/repos/"+repository+"/releases/latest", header, &release); err != nil {
		slog.Warn("the update check failed", "error", err)
		return a.latest
	}

	a.latest = &Release{Version: strings.TrimPrefix(release.Tag, "v"), Notes: release.Page}
	return a.latest
}
