package providers

import (
	"context"
	"errors"
	"path/filepath"
)

const claudeReleases = "https://downloads.claude.ai/claude-code-releases"

var claudeEfforts = []string{"low", "medium", "high", "xhigh", "max"}

var claude = &cli{
	Name:    "claude",
	Label:   "Claude Code",
	model:   "claude-sonnet-5-6",
	effort:  "medium",
	binary:  "claude",
	home:    "CLAUDE_CONFIG_DIR",
	signIn:  []string{"setup-token"},
	domains: []string{"api.anthropic.com", "claude.ai", "platform.claude.com"},
	Models: []Model{
		{ID: "claude-opus-5-6", Name: "Opus 5.6", Efforts: claudeEfforts},
		{ID: "claude-fable-5-2", Name: "Fable 5.2", Efforts: claudeEfforts},
		{ID: "claude-sonnet-5-6", Name: "Sonnet 5.6", Efforts: claudeEfforts},
		{ID: "claude-haiku-5-5", Name: "Haiku 5.5", Efforts: claudeEfforts},
	},
	latest: func(ctx context.Context) (string, error) {
		return fetchText(ctx, claudeReleases+"/latest")
	},
	download: func(ctx context.Context, version, folder string) error {
		platform := arch("linux-x64", "linux-arm64")

		var manifest struct {
			Platforms map[string]struct {
				Checksum string `json:"checksum"`
			} `json:"platforms"`
		}
		if err := fetchJSON(ctx, claudeReleases+"/"+version+"/manifest.json", &manifest); err != nil {
			return err
		}

		sum := manifest.Platforms[platform].Checksum
		if sum == "" {
			return errors.New("the release has no checksum for " + platform)
		}

		return saveBinary(ctx, claudeReleases+"/"+version+"/"+platform+"/claude", sum, filepath.Join(folder, "claude"))
	},
	hasSignIn: func(string) bool { return false },
}
