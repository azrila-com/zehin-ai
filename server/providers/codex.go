package providers

import (
	"context"
	"errors"
	"strings"
)

const codexReleases = "https://releases.openai.com/codex"

var codexEfforts = []string{"low", "medium", "high", "xhigh", "max"}

var codex = &cli{
	Name:    "codex",
	Label:   "Codex",
	model:   "gpt-6.2-sol",
	effort:  "medium",
	binary:  "bin/codex",
	home:    "CODEX_HOME",
	signIn:  []string{"login", "--device-auth"},
	signOut: []string{"logout"},
	domains: []string{"chatgpt.com", "api.openai.com", "auth.openai.com"},
	Models: []Model{
		{ID: "gpt-6.3-astra", Name: "GPT-6.3 Astra", Efforts: codexEfforts},
		{ID: "gpt-6.2-sol", Name: "GPT-6.2 Sol", Efforts: codexEfforts},
		{ID: "gpt-6.1-terra", Name: "GPT-6.1 Terra", Efforts: codexEfforts},
		{ID: "gpt-6-luna", Name: "GPT-6 Luna", Efforts: codexEfforts},
	},
	latest: func(ctx context.Context) (string, error) {
		var release struct {
			Tag string `json:"tag_name"`
		}
		if err := fetchJSON(ctx, codexReleases+"/channels/latest", &release); err != nil {
			return "", err
		}

		return strings.TrimPrefix(release.Tag, "rust-v"), nil
	},
	download: func(ctx context.Context, version, folder string) error {
		name := "codex-package-" + arch("x86_64", "aarch64") + "-unknown-linux-musl.tar.gz"

		var release struct {
			Assets []struct {
				Name   string `json:"name"`
				Digest string `json:"digest"`
				URL    string `json:"browser_download_url"`
			} `json:"assets"`
		}
		if err := fetchJSON(ctx, codexReleases+"/releases/"+version+"/release.json", &release); err != nil {
			return err
		}

		for _, asset := range release.Assets {
			if asset.Name == name {
				return unpack(ctx, asset.URL, strings.TrimPrefix(asset.Digest, "sha256:"), folder)
			}
		}

		return errors.New("the release has no package " + name)
	},
	hasSignIn: func(home string) bool { return exists(home, "auth.json") },
}
