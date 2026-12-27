package providers

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/azrila-com/zehin-ai/server/db"
)

type cli struct {
	Name   string
	Label  string
	Models []Model

	model   string
	effort  string
	binary  string
	home    string
	signIn  []string
	signOut []string
	domains []string

	latest    func(ctx context.Context) (string, error)
	download  func(ctx context.Context, version, folder string) error
	hasSignIn func(home string) bool
	secrets   func(row db.Provider) []string
	prepare   func(state string, launch Launch, shared bool) error
	command   func(launch Launch) Command
	parse     func(line []byte) []Event
	kind      func(problem string) string
	after     func(state, session string) []Event
}

var order = []string{"claude", "codex"}

var clis = map[string]*cli{
	"claude": claude,
	"codex":  codex,
}

func (c *cli) find(id string) (Model, bool) {
	for _, model := range c.Models {
		if model.ID == id {
			return model, true
		}
	}

	return Model{ID: id, Name: id}, false
}

func label(effort string) string {
	if effort == "xhigh" {
		return "Extra high"
	}

	return strings.ToUpper(effort[:1]) + effort[1:]
}

func list(names []string) string {
	return strings.Join(names, ", ")
}

func exists(path ...string) bool {
	_, err := os.Stat(filepath.Join(path...))
	return err == nil
}

func empty(folder string) {
	entries, _ := os.ReadDir(folder)

	for _, entry := range entries {
		os.RemoveAll(filepath.Join(folder, entry.Name()))
	}
}

func arch(amd64, arm64 string) string {
	if runtime.GOARCH == "arm64" {
		return arm64
	}

	return amd64
}
