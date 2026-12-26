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

	project, err := c.queries.CreateProject(ctx, db.CreateProjectParams{
		Name: t.Name(), Icon: "folder", Color: "gray",
		CoordinatorProvider: "claude", CoordinatorModel: "test", CoordinatorEffort: "high",
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		c.discard(ctx, project.ID)
		pool.Exec(ctx, "delete from projects where id = $1", project.ID)
	})

	if err := c.queries.SetProjectEnvironment(ctx, db.SetProjectEnvironmentParams{ID: project.ID, Network: "full", Domains: []string{}}); err != nil {
		t.Fatal(err)
	}
	if project, err = c.queries.Project(ctx, project.ID); err != nil {
		t.Fatal(err)
	}

	return c, project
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

func TestFileChangesReachARunningEnvironment(t *testing.T) {
	c, project := withDatabase(t)
	ctx := t.Context()
	r := c.newThread(t, project, "one")

	first, err := c.put(project.ID, "a.txt", nil, "A")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.treeFolder(project.ID)); err == nil {
		t.Fatal("the folder is there before the first environment of the project")
	}

	seen, err := c.step(r, "cat; echo; ls /files | xargs; grep ' /files ' /proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seen, "PROMPT\na.txt\n") || strings.Contains(seen, "deleted") {
		t.Errorf("the first step printed %q", seen)
	}

	before, _ := os.Stat(c.treeFolder(project.ID))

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
	if _, err := c.deliverFile(ctx, r, "d.txt"); err != nil {
		t.Fatal(err)
	}

	if seen := c.inside(t, r, "ls /files | xargs && cat /files/d.txt"); seen != "a2.txt d.txt docs\nD" {
		t.Errorf("after the delivery the environment sees %q", seen)
	}

	c.leaveEnvironment(ctx, r)

	if _, err := c.deleteFile(ctx, &fileID{Project: project.ID, File: docs.Body.ID}); err != nil {
		t.Fatal(err)
	}

	seen, err = c.step(r, "cat; echo; ls /files | xargs; grep ' /files ' /proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seen, "PROMPT\na2.txt d.txt\n") || strings.Contains(seen, "deleted") {
		t.Errorf("the second step printed %q", seen)
	}

	after, _ := os.Stat(c.treeFolder(project.ID))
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

	if err := c.showFiles(ctx, project.ID); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(c.treeFolder(project.ID)); len(left) != 1 || left[0].Name() != "base.txt" {
		t.Errorf("the folder holds %v at the end", left)
	}
}
