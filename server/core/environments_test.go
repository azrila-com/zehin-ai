package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
	"github.com/azrila-com/zehin-ai/server/providers"
)

func withDocker(t *testing.T, pool *pgxpool.Pool) *Core {
	image := os.Getenv("ZEHIN_TEST_IMAGE")
	if image == "" {
		t.Skip("set ZEHIN_TEST_IMAGE to an environment image to run the tests that need Docker")
	}

	containers, err := box.New("")
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.MkdirTemp("", "zehin-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(data) })

	bus := events.New()
	config := Config{Data: data, EnvImage: image, Runtime: os.Getenv("ZEHIN_ENV_RUNTIME")}
	c := New(pool, bus, providers.New(pool, bus, containers, data, image), containers, config)

	if err := os.MkdirAll(c.providers.Folder(), 0o755); err != nil {
		t.Fatal(err)
	}

	return c
}

func withEnvironment(t *testing.T) (*Core, *run) {
	c := withDocker(t, nil)

	project := db.Project{ID: uuid.New(), Network: "full"}
	thread := db.Thread{ID: uuid.New(), ProjectID: project.ID, Environment: true}

	t.Cleanup(func() { c.removeEnvironment(context.Background(), thread) })

	return c, c.runOf(t, project, thread)
}

func (c *Core) runOf(t *testing.T, project db.Project, thread db.Thread) *run {
	t.Helper()

	r := &run{subject: subject{conv: conversation{project: project.ID, thread: &thread.ID}, project: project, thread: &thread}}
	if err := os.MkdirAll(c.stateFolder(r.conv), 0o755); err != nil {
		t.Fatal(err)
	}

	return r
}

func (c *Core) inside(t *testing.T, r *run, script string) string {
	t.Helper()

	output, err := c.box.Do(t.Context(), environmentName(r.thread.ID), box.Spec{User: insideUser, Command: []string{"sh", "-c", script}})
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(output)
}

func (c *Core) signIn(t *testing.T) {
	t.Helper()

	if err := os.MkdirAll(c.providers.Home("codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.providers.Home("codex"), "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (c *Core) removeSignIn(t *testing.T) {
	t.Helper()

	if err := os.RemoveAll(c.providers.Home("codex")); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentSeesFilesThatChangeWhileItRuns(t *testing.T) {
	c, r := withEnvironment(t)
	ctx := t.Context()

	tree := c.treeFolder(r.project.ID)
	files := []db.File{{ID: uuid.New(), Name: "first.txt"}}

	show := func() {
		t.Helper()

		for _, file := range files {
			if err := os.MkdirAll(filepath.Dir(c.filePath(r.project.ID, file.ID)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(c.filePath(r.project.ID, file.ID), []byte(file.Name), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(tree, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := mirror(tree, arrange(files, func(file uuid.UUID) string { return c.filePath(r.project.ID, file) })); err != nil {
			t.Fatal(err)
		}
	}

	show()

	if _, _, err := c.environment(ctx, r); err != nil {
		t.Fatal(err)
	}

	files = append(files[:0], db.File{ID: uuid.New(), Name: "second.txt"}, db.File{ID: uuid.New(), Name: "third.txt"})
	show()

	if seen := c.inside(t, r, "cd /files && ls | xargs && cat second.txt"); seen != "second.txt third.txt\nsecond.txt" {
		t.Errorf("the environment sees %q under /files", seen)
	}
	if mount := c.inside(t, r, "grep ' /files ' /proc/self/mountinfo"); strings.Contains(mount, "deleted") || !strings.Contains(mount, " ro") {
		t.Errorf("the mount of /files is %q", mount)
	}
	if denied := c.inside(t, r, "touch /files/mine 2>&1 || echo denied"); !strings.HasSuffix(denied, "denied") {
		t.Errorf("the environment can write to /files: %q", denied)
	}

	if err := c.box.Stop(ctx, environmentName(r.thread.ID)); err != nil {
		t.Fatal(err)
	}

	files = append(files, db.File{ID: uuid.New(), Name: "fourth.txt"})
	show()

	if _, _, err := c.environment(ctx, r); err != nil {
		t.Fatal(err)
	}
	if seen := c.inside(t, r, "ls /files | xargs"); seen != "fourth.txt second.txt third.txt" {
		t.Errorf("the environment sees %q under /files after a restart", seen)
	}
}

func TestEnvironmentIsReplacedWhenItDoesNotStartAnyMore(t *testing.T) {
	c, r := withEnvironment(t)
	ctx := t.Context()

	c.signIn(t)

	name, note, err := c.environment(ctx, r)
	if err != nil || note != "" {
		t.Fatalf("a new environment gave the note %q and the error %v", note, err)
	}

	c.inside(t, r, "touch /work/old")

	if err := c.box.Stop(ctx, name); err != nil {
		t.Fatal(err)
	}
	c.removeSignIn(t)

	if _, err := c.box.Create(ctx, c.shape(name+kept, c.config.EnvImage, r.project)); err != nil {
		t.Fatal(err)
	}

	for attempt := 1; attempt < maxAttempts; attempt++ {
		if _, _, err := c.environment(ctx, r); err == nil {
			t.Fatalf("attempt %d started an environment that cannot start", attempt)
		}
		if !c.box.Exists(ctx, name) || c.box.Exists(ctx, name+spare) {
			t.Fatalf("attempt %d did not keep the environment as it was", attempt)
		}
	}

	again, note, err := c.environment(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	if again != name || note != fmt.Sprintf(replaced, name+kept) {
		t.Errorf("the last attempt gave the environment %q and the note %q", again, note)
	}
	if !c.box.Running(ctx, name) || c.box.Exists(ctx, name+spare) {
		t.Error("the new environment does not run under the name of the thread, or the spare one is still there")
	}
	if left := c.inside(t, r, "ls /work | xargs"); left != "" {
		t.Errorf("the new environment has %q from the old one", left)
	}

	c.signIn(t)

	old, err := c.box.Take(ctx, name+kept, "/work/old")
	if err != nil {
		t.Fatalf("the old environment is not kept with its content: %v", err)
	}
	old.Close()

	if c.box.Running(ctx, name+kept) {
		t.Error("the old environment runs")
	}

	if err := c.box.Stop(ctx, name); err != nil {
		t.Fatal(err)
	}
	if _, note, err := c.environment(ctx, r); err != nil || note != "" {
		t.Errorf("the next start of the new environment gave the note %q and the error %v", note, err)
	}

	c.removeEnvironment(ctx, *r.thread)

	for _, other := range []string{"", spare, kept} {
		if c.box.Exists(ctx, name+other) {
			t.Errorf("the container %s is still there after the environment was removed", name+other)
		}
	}
}

func TestEnvironmentIsReplacedOnlyAfterFailedStartsInARow(t *testing.T) {
	c, r := withEnvironment(t)
	ctx := t.Context()

	c.signIn(t)

	name, _, err := c.environment(ctx, r)
	if err != nil {
		t.Fatal(err)
	}

	for round := range 2 {
		if err := c.box.Stop(ctx, name); err != nil {
			t.Fatal(err)
		}
		c.removeSignIn(t)

		for attempt := 1; attempt < maxAttempts; attempt++ {
			if _, _, err := c.environment(ctx, r); err == nil {
				t.Fatalf("round %d, attempt %d started an environment that cannot start", round, attempt)
			}
		}
		if c.box.Exists(ctx, name+kept) || c.box.Exists(ctx, name+spare) {
			t.Fatalf("round %d replaced the environment before the last attempt", round)
		}

		c.signIn(t)

		if _, note, err := c.environment(ctx, r); err != nil || note != "" {
			t.Fatalf("round %d gave the note %q and the error %v after the problem went away", round, note, err)
		}
	}
}

func TestEnvironmentStaysWhenNoNewOneStarts(t *testing.T) {
	c, r := withEnvironment(t)
	ctx := t.Context()

	name, _, err := c.environment(ctx, r)
	if err != nil {
		t.Fatal(err)
	}

	c.inside(t, r, "touch /work/old")

	if err := c.box.Stop(ctx, name); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(c.stateFolder(r.conv)); err != nil {
		t.Fatal(err)
	}

	for attempt := 1; attempt <= maxAttempts+1; attempt++ {
		_, _, err := c.environment(ctx, r)
		if err == nil {
			t.Fatalf("attempt %d started an environment without its state folder", attempt)
		}
		if tried := strings.Contains(err.Error(), "A new environment did not start either"); tried != (attempt >= maxAttempts) {
			t.Errorf("attempt %d gave %v", attempt, err)
		}
		if !c.box.Exists(ctx, name) || c.box.Exists(ctx, name+spare) || c.box.Exists(ctx, name+kept) {
			t.Fatalf("attempt %d did not keep the environment as it was", attempt)
		}
	}

	if err := os.MkdirAll(c.stateFolder(r.conv), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, note, err := c.environment(ctx, r); err != nil || note != "" {
		t.Fatalf("the environment gave the note %q and the error %v after the problem went away", note, err)
	}
	if left := c.inside(t, r, "ls /work | xargs"); left != "old" {
		t.Errorf("the environment has %q under /work, not its old content", left)
	}
}

func TestNewEnvironmentThatFailsIsRemoved(t *testing.T) {
	c, r := withEnvironment(t)
	r.project.Variables = "PATH=/nowhere"

	if _, _, err := c.environment(t.Context(), r); err == nil {
		t.Fatal("an environment that cannot run its start command gave no error")
	}
	if c.box.Exists(t.Context(), environmentName(r.thread.ID)) {
		t.Error("a new environment that failed is still there")
	}
}
