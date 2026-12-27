package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
)

func withDatabase(t *testing.T) (*Core, db.Project) {
	address := os.Getenv("ZEHIN_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("set ZEHIN_TEST_DATABASE_URL to a development database to run the tests that need PostgreSQL")
	}

	ctx := context.Background()

	pool, err := db.Open(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	c := withDocker(t, pool)

	return c, c.newProject(t, t.Name())
}

func (c *Core) newProject(t *testing.T, name string) db.Project {
	t.Helper()

	ctx := context.Background()

	project, err := c.queries.CreateProject(ctx, db.CreateProjectParams{
		Name: name, Icon: "folder", Color: "gray",
		CoordinatorProvider: "claude", CoordinatorModel: "test", CoordinatorEffort: "high",
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		c.discard(ctx, project.ID)
		c.pool.Exec(ctx, "delete from projects where id = $1", project.ID)
	})

	if err := c.queries.SetProjectEnvironment(ctx, db.SetProjectEnvironmentParams{ID: project.ID, Network: "full", Domains: []string{}}); err != nil {
		t.Fatal(err)
	}
	if project, err = c.queries.Project(ctx, project.ID); err != nil {
		t.Fatal(err)
	}

	return project
}

func (c *Core) newThread(t *testing.T, project db.Project, name string) *run {
	t.Helper()

	thread, err := c.queries.CreateThread(t.Context(), db.CreateThreadParams{
		ProjectID: project.ID, Name: name, Assignment: "Test", Environment: true,
		Repositories: json.RawMessage("[]"), Secret: uuid.New().String(),
	})
	if err != nil {
		t.Fatal(err)
	}

	r := c.runOf(t, project, thread)

	r.step, err = c.queries.StartStep(t.Context(), db.StartStepParams{
		ProjectID: project.ID, ThreadID: &thread.ID, Provider: "claude", Model: "test", Effort: "high", Attempt: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func (c *Core) put(project uuid.UUID, name string, parent *uuid.UUID, content string) (uuid.UUID, error) {
	file := uuid.New()

	query := url.Values{"name": {name}}
	if parent != nil {
		query.Set("parent", parent.String())
	}

	mux := http.NewServeMux()
	c.Mount(mux)

	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequest(http.MethodPut, path(project, "/files/"+file.String())+"?"+query.Encode(), strings.NewReader(content)))

	if answer.Code != http.StatusNoContent {
		return file, fmt.Errorf("the upload of %s answered %d: %s", name, answer.Code, answer.Body)
	}

	return file, nil
}

func (c *Core) step(r *run, script string) (string, error) {
	ctx := context.Background()

	process, err := c.launchInEnvironment(ctx, r, box.Spec{Command: []string{"sh", "-c", script}, Input: "PROMPT"})
	if err != nil {
		return "", err
	}

	output, _ := io.ReadAll(process.Output)

	code, stderr, err := process.Wait(ctx)
	if err == nil && code != 0 {
		err = fmt.Errorf("exit code %d: %s%s", code, output, stderr)
	}

	return string(output), err
}

func held(t *testing.T, folder string) string {
	t.Helper()

	var entries []string

	err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
		if err != nil || path == folder {
			return err
		}

		inside, _ := filepath.Rel(folder, path)
		if entry.IsDir() {
			entries = append(entries, inside+"/")
			return nil
		}

		content, err := os.ReadFile(path)
		entries = append(entries, inside+"="+string(content))

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return strings.Join(entries, " ")
}

func TestFileChangesReachARunningEnvironment(t *testing.T) {
	c, project := withDatabase(t)
	ctx := t.Context()
	r := c.newThread(t, project, "one")
	tree := c.treeFolder(project.ID)

	first, err := c.put(project.ID, "a.txt", nil, "A")
	if err != nil {
		t.Fatal(err)
	}

	before, err := os.Stat(tree)
	if err != nil {
		t.Fatalf("the folder is not there after the first file of the project: %v", err)
	}

	seen, err := c.step(r, "cat; echo; ls /files | xargs; grep ' /files ' /proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seen, "PROMPT\na.txt\n") || strings.Contains(seen, "deleted") {
		t.Errorf("the first step printed %q", seen)
	}

	folder := &folderInput{Project: project.ID}
	folder.Body.Name = "docs"

	docs, err := c.createFolder(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.put(project.ID, "c.txt", &docs.Body.ID, "C"); err != nil {
		t.Fatal(err)
	}

	second, err := c.put(project.ID, "b.txt", nil, "B")
	if err != nil {
		t.Fatal(err)
	}

	if seen := c.inside(t, r, "cd /files && find . | sort | xargs"); seen != ". ./a.txt ./b.txt ./docs ./docs/c.txt" {
		t.Errorf("after the uploads the environment sees %q", seen)
	}

	renamed := &renameFileInput{Project: project.ID, File: first}
	renamed.Body.Name = "a2.txt"

	if _, err := c.renameFile(ctx, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := c.deleteFile(ctx, &fileID{Project: project.ID, File: second}); err != nil {
		t.Fatal(err)
	}

	if seen := c.inside(t, r, "cd /files && find . | sort | xargs && cat a2.txt docs/c.txt"); seen != ". ./a2.txt ./docs ./docs/c.txt\nAC" {
		t.Errorf("after the rename and the delete the environment sees %q", seen)
	}

	c.inside(t, r, "echo D > /work/d.txt")
	if _, err := c.deliverFromEnvironment(ctx, r, "d.txt"); err != nil {
		t.Fatal(err)
	}

	if seen := c.inside(t, r, "ls /files | xargs && cat /files/threads/one/d.txt"); seen != "a2.txt docs threads\nD" {
		t.Errorf("after the delivery the environment sees %q", seen)
	}

	c.leaveEnvironment(ctx, r)

	if _, err := c.deleteFile(ctx, &fileID{Project: project.ID, File: docs.Body.ID}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "stray.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	seen, err = c.step(r, "cat; echo; ls /files | xargs; grep ' /files ' /proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seen, "PROMPT\na2.txt stray.txt threads\n") || strings.Contains(seen, "deleted") {
		t.Errorf("the second step printed %q. The start of a step must leave the folder as it is.", seen)
	}

	if _, err := c.put(project.ID, "e.txt", nil, "E"); err != nil {
		t.Fatal(err)
	}
	if seen := c.inside(t, r, "ls /files | xargs"); seen != "a2.txt e.txt threads" {
		t.Errorf("after the next change the environment sees %q", seen)
	}

	after, _ := os.Stat(tree)
	if !os.SameFile(before, after) {
		t.Error("the folder was replaced")
	}
}

func TestServerStartBringsTheFilesFoldersUpToDate(t *testing.T) {
	c, project := withDatabase(t)
	ctx := t.Context()
	tree := c.treeFolder(project.ID)

	folder := &folderInput{Project: project.ID}
	folder.Body.Name = "docs"

	docs, err := c.createFolder(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	for name, parent := range map[string]*uuid.UUID{"a.txt": nil, "b.txt": nil, "c.txt": &docs.Body.ID} {
		if _, err := c.put(project.ID, name, parent, strings.ToUpper(name[:1])); err != nil {
			t.Fatal(err)
		}
	}

	before, _ := os.Stat(tree)

	for _, gone := range []string{"a.txt", "b.txt", "docs"} {
		if err := os.RemoveAll(filepath.Join(tree, gone)); err != nil {
			t.Fatal(err)
		}
	}
	for _, stray := range []string{"a.txt", "stray.txt"} {
		if err := os.WriteFile(filepath.Join(tree, stray), []byte("stray"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	older := c.newProject(t, t.Name()+", without a folder")
	old := db.SaveFileParams{ID: uuid.New(), ProjectID: older.ID, Name: "old.txt", Author: "owner"}

	if _, err := c.store(older.ID, old.ID, strings.NewReader("OLD")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.queries.SaveFile(ctx, old); err != nil {
		t.Fatal(err)
	}

	empty := c.newProject(t, t.Name()+", without files")

	if err := c.showAllFiles(ctx); err != nil {
		t.Fatal(err)
	}

	if have := held(t, tree); have != "a.txt=A b.txt=B docs/ docs/c.txt=C" {
		t.Errorf("the folder holds %q after the start", have)
	}
	if have := held(t, c.treeFolder(older.ID)); have != "old.txt=OLD" {
		t.Errorf("the folder of a project that had none holds %q after the start", have)
	}
	if have := held(t, c.treeFolder(empty.ID)); have != "" {
		t.Errorf("the folder of a project without files holds %q after the start", have)
	}

	after, _ := os.Stat(tree)
	if !os.SameFile(before, after) {
		t.Error("the folder was replaced")
	}
}

func TestThreadLearnsThatItsEnvironmentIsNew(t *testing.T) {
	c, project := withDatabase(t)
	ctx := t.Context()
	r := c.newThread(t, project, "one")

	c.signIn(t)

	if _, err := c.put(project.ID, "a.txt", nil, "A"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.step(r, "cat > /dev/null; touch /work/old"); err != nil {
		t.Fatal(err)
	}

	c.leaveEnvironment(ctx, r)
	c.removeSignIn(t)

	for attempt := 1; attempt < maxAttempts; attempt++ {
		if _, err := c.step(r, "cat"); err == nil {
			t.Fatalf("attempt %d ran in an environment that cannot start", attempt)
		}
	}

	seen, err := c.step(r, "cat; echo; echo work: $(ls /work); echo files: $(ls /files)")
	if err != nil {
		t.Fatal(err)
	}

	note := fmt.Sprintf(replaced, environmentName(r.thread.ID)+kept)
	if seen != "PROMPT\nNote from the server:\n"+note+"\n\nwork:\nfiles: a.txt\n" {
		t.Errorf("the step in the new environment printed %q", seen)
	}

	c.leaveEnvironment(ctx, r)

	if seen, err := c.step(r, "cat"); err != nil || seen != "PROMPT" {
		t.Errorf("the next step printed %q and gave the error %v", seen, err)
	}

	unread := db.UnreadNoticesParams{ProjectID: project.ID, ThreadID: r.conv.thread}

	if waiting, err := c.queries.UnreadNotices(ctx, unread); err != nil || len(waiting) != 0 {
		t.Errorf("the note waits for another step, but this step read it: %v, %v", waiting, err)
	}

	c.requeue(ctx, r, "retry", "The run failed.")

	if waiting, err := c.queries.UnreadNotices(ctx, unread); err != nil || len(waiting) != 1 || waiting[0].Body != note {
		t.Errorf("the note does not wait for the next attempt: %v, %v", waiting, err)
	}
}

func TestThreadsOfOneProjectLaunchTogether(t *testing.T) {
	c, project := withDatabase(t)
	ctx := t.Context()

	if _, err := c.put(project.ID, "base.txt", nil, "BASE"); err != nil {
		t.Fatal(err)
	}

	const threads, rounds = 5, 4

	stop := make(chan struct{})

	var changing sync.WaitGroup
	changing.Go(func() {
		for n := 0; ; n++ {
			select {
			case <-stop:
				return
			default:
			}

			file, err := c.put(project.ID, fmt.Sprintf("other-%d.txt", n), nil, "x")
			if err == nil {
				_, err = c.deleteFile(ctx, &fileID{Project: project.ID, File: file})
			}
			if err != nil {
				t.Error(err)
				return
			}
		}
	})

	var working sync.WaitGroup
	var mu sync.Mutex
	var first os.FileInfo

	for n := range threads {
		r := c.newThread(t, project, fmt.Sprint("thread ", n))

		working.Go(func() {
			for round := range rounds {
				seen, err := c.step(r, "cat > /dev/null; cat /files/base.txt; echo; grep ' /files ' /proc/self/mountinfo")
				if err != nil {
					t.Errorf("thread %d, step %d: %v", n, round, err)
					return
				}
				if !strings.HasPrefix(seen, "BASE\n") || strings.Contains(seen, "deleted") {
					t.Errorf("thread %d, step %d printed %q", n, round, seen)
				}

				now, _ := os.Stat(c.treeFolder(project.ID))

				mu.Lock()
				if first == nil {
					first = now
				}
				if !os.SameFile(first, now) {
					t.Errorf("thread %d, step %d: the folder was replaced", n, round)
				}
				mu.Unlock()

				c.leaveEnvironment(ctx, r)
			}
		})
	}

	working.Wait()
	close(stop)
	changing.Wait()

	if have := held(t, c.treeFolder(project.ID)); have != "base.txt=BASE" {
		t.Errorf("the folder holds %q at the end", have)
	}
}
