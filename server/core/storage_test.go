package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/db/dbtest"
	"github.com/azrila-com/zehin-ai/server/events"
)

type endless byte

type paused struct {
	before  func()
	content io.Reader
}

func TestCleanName(t *testing.T) {
	accepted := map[string]string{
		"report.pdf":                 "report.pdf",
		"  release notes.md ":        "release notes.md",
		".env":                       ".env",
		"...":                        "...",
		"a\\b":                       "a\\b",
		"Hesabat (2).pdf":            "Hesabat (2).pdf",
		strings.Repeat("a", maxName): strings.Repeat("a", maxName),
		strings.Repeat("ə", 127):     strings.Repeat("ə", 127),
	}

	for given, want := range accepted {
		if name, err := cleanName(given); err != nil || name != want {
			t.Errorf("cleanName(%q) = %q, %v, want %q", given, name, err, want)
		}
	}

	refused := []string{
		"",
		"   ",
		".",
		"..",
		"memory/release.md",
		"/",
		"two\nlines",
		"tab\there",
		"zero\x00byte",
		"broken\xff",
		strings.Repeat("a", maxName+1),
		strings.Repeat("ə", 128),
	}

	for _, given := range refused {
		if name, err := cleanName(given); !errors.Is(err, errBadName) {
			t.Errorf("cleanName(%q) = %q, %v, want a refusal", given, name, err)
		}
	}
}

func TestNumbered(t *testing.T) {
	cases := []struct {
		name   string
		number int
		want   string
	}{
		{"report.pdf", 1, "report.pdf"},
		{"report.pdf", 2, "report (2).pdf"},
		{"report.pdf", 12, "report (12).pdf"},
		{"report (2).pdf", 2, "report (2) (2).pdf"},
		{"archive.tar.gz", 3, "archive.tar (3).gz"},
		{"notes", 2, "notes (2)"},
		{".env", 2, ".env (2)"},
		{"name.", 2, "name. (2)"},
		{"Meeting 3.5 notes", 2, "Meeting 3.5 notes (2)"},
		{"şəkil.PNG", 2, "şəkil (2).PNG"},
		{"two\nlines.txt", 2, "two\nlines (2).txt"},
	}

	for _, c := range cases {
		if got := numbered(c.name, c.number); got != c.want {
			t.Errorf("numbered(%q, %d) = %q, want %q", c.name, c.number, got, c.want)
		}
	}
}

func TestNumberedKeepsTheLimits(t *testing.T) {
	cases := []struct {
		name   string
		number int
		want   string
	}{
		{strings.Repeat("a", maxName), 2, strings.Repeat("a", maxName-4) + " (2)"},
		{strings.Repeat("a", maxName-4) + ".pdf", 2, strings.Repeat("a", maxName-8) + " (2).pdf"},
		{strings.Repeat("a", maxName-4) + ".pdf", 10, strings.Repeat("a", maxName-9) + " (10).pdf"},
		{strings.Repeat("ə", 125) + ".pdf", 2, strings.Repeat("ə", 123) + " (2).pdf"},
		{strings.Repeat("ə", 127), 2, strings.Repeat("ə", 125) + " (2)"},
		{strings.Repeat("a", maxName+50), 2, strings.Repeat("a", maxName-4) + " (2)"},
	}

	for _, c := range cases {
		got := numbered(c.name, c.number)
		if got != c.want {
			t.Errorf("numbered(%d characters, %d) = %q, want %q", utf8.RuneCountInString(c.name), c.number, got, c.want)
		}
		if _, err := cleanName(got); err != nil {
			t.Errorf("%q is not a valid name: %v", got, err)
		}
	}
}

func TestFolderName(t *testing.T) {
	cases := map[string]string{
		"Export error":                  "Export error",
		"  Fix CI/CD  ":                 "Fix CI-CD",
		"a/b/c":                         "a-b-c",
		"line\nbreak":                   "line-break",
		"":                              "thread",
		" . ":                           "thread",
		"..":                            "thread",
		"broken\xffname":                "brokenname",
		strings.Repeat("a", maxName+50): strings.Repeat("a", maxName),
		strings.Repeat("ə", 200):        strings.Repeat("ə", 127),
		strings.Repeat("a", 199) + " b": strings.Repeat("a", 199),
	}

	for given, want := range cases {
		got := folderName(given)
		if got != want {
			t.Errorf("folderName(%q) = %q, want %q", given, got, want)
		}
		if _, err := cleanName(got); err != nil {
			t.Errorf("folderName(%q) = %q is not a valid name: %v", given, got, err)
		}
	}
}

func TestPlacementFolders(t *testing.T) {
	baku, err := time.LoadLocation("Asia/Baku")
	if err != nil {
		t.Fatal(err)
	}

	late := time.Date(2026, time.December, 31, 21, 30, 0, 0, time.UTC)

	if got := chatFolder(late); !slices.Equal(got, []string{"chat", "2026-12"}) {
		t.Errorf("chatFolder in UTC = %v", got)
	}
	if got := chatFolder(late.In(baku)); !slices.Equal(got, []string{"chat", "2027-01"}) {
		t.Errorf("chatFolder in Baku = %v", got)
	}
	if got := threadFolder(db.Thread{Name: "Fix CI/CD"}); !slices.Equal(got, []string{"threads", "Fix CI-CD"}) {
		t.Errorf("threadFolder = %v", got)
	}
}

func TestNames(t *testing.T) {
	cases := map[string][]string{
		"":                     nil,
		"/":                    nil,
		"memory":               {"memory"},
		"memory/release.md":    {"memory", "release.md"},
		"/chat/2026-12/":       {"chat", "2026-12"},
		"a//b":                 {"a", "", "b"},
		"threads/Export error": {"threads", "Export error"},
	}

	for given, want := range cases {
		if got := names(given); !slices.Equal(got, want) {
			t.Errorf("names(%q) = %q, want %q", given, got, want)
		}
	}
}

func TestSampleTellsTextFromBinary(t *testing.T) {
	cut := strings.Repeat("a", textSample-1) + "ə and more"

	cases := []struct {
		name    string
		content string
		text    bool
	}{
		{"empty", "", true},
		{"plain", "release notes\n", true},
		{"azerbaijani", "Layihənin yaddaşı: buraxılış cümə axşamı günüdür.\n", true},
		{"json", `{"ok":true}`, true},
		{"long text", strings.Repeat("line\n", 4000), true},
		{"character split by the sample", cut, true},
		{"png", "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR", false},
		{"zero byte", "text\x00text", false},
		{"latin-1", "caf\xe9", false},
		{"utf-16", "\xff\xfer\x00e\x00", false},
		{"binary after the sample", strings.Repeat("a", textSample) + "\x00\xff", true},
		{"broken character at the end of a short file", "abc\xc9", false},
	}

	for _, c := range cases {
		start := &sample{}

		for rest := c.content; rest != ""; {
			part := rest[:min(len(rest), 3000)]
			rest = rest[len(part):]

			if written, err := io.WriteString(start, part); written != len(part) || err != nil {
				t.Fatalf("%s: wrote %d of %d bytes, %v", c.name, written, len(part), err)
			}
		}

		if got := start.text(); got != c.text {
			t.Errorf("%s: text is %v, want %v", c.name, got, c.text)
		}
		if len(start.start) > textSample {
			t.Errorf("%s: the sample holds %d bytes", c.name, len(start.start))
		}
	}
}

func TestWriteStoresTheFileAndItsRecord(t *testing.T) {
	c, project := newCore(t)
	thread, step := newThread(t, c, project, "Export error")

	file := save(t, c, db.SaveFileParams{
		ID:        uuid.New(),
		ProjectID: project.ID,
		Name:      " report.md ",
		MediaType: "text/markdown",
		Author:    "thread",
		StepID:    &step.ID,
		ThreadID:  &thread.ID,
	}, nil, "# Report\n")

	if file.Name != "report.md" || file.ParentID != nil || file.Folder {
		t.Errorf("saved %q in %v, folder %v", file.Name, file.ParentID, file.Folder)
	}
	if file.Size != 9 || file.MediaType != "text/markdown" || file.Text == nil || !*file.Text {
		t.Errorf("size %d, media type %q, text %v", file.Size, file.MediaType, file.Text)
	}
	if file.Author != "thread" || file.StepID == nil || *file.StepID != step.ID || file.ThreadID == nil || *file.ThreadID != thread.ID {
		t.Errorf("author %q, step %v, thread %v", file.Author, file.StepID, file.ThreadID)
	}
	if time.Since(file.CreatedAt) > time.Minute {
		t.Errorf("time is %v", file.CreatedAt)
	}
	if got := stored(t, c, file); got != "# Report\n" {
		t.Errorf("stored %q", got)
	}

	picture := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "pixel.png", Author: "owner"}, nil, "\x89PNG\r\n\x1a\n\x00")
	if picture.Text == nil || *picture.Text || picture.Author != "owner" || picture.StepID != nil {
		t.Errorf("text %v, author %q, step %v", picture.Text, picture.Author, picture.StepID)
	}
}

func TestWriteNumbersATakenName(t *testing.T) {
	c, project := newCore(t)

	folder := makeFolder(t, c, project, nil, "docs")

	for _, parent := range []*uuid.UUID{nil, &folder.ID} {
		var got []string
		for range 3 {
			file := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, ParentID: parent, Name: "report.pdf", Author: "owner"}, nil, "x")
			got = append(got, file.Name)
		}

		if want := []string{"report.pdf", "report (2).pdf", "report (3).pdf"}; !slices.Equal(got, want) {
			t.Errorf("in folder %v the names are %q, want %q", parent, got, want)
		}
	}

	save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "docs (2)", Author: "owner"}, nil, "x")

	if file := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "docs", Author: "owner"}, nil, "x"); file.Name != "docs (3)" {
		t.Errorf("a file with the name of a folder is %q, want %q", file.Name, "docs (3)")
	}
}

func TestWriteCreatesFoldersWhenNeeded(t *testing.T) {
	c, project := newCore(t)
	thread, step := newThread(t, c, project, "Export error")
	ctx := context.Background()

	first := save(t, c, db.SaveFileParams{
		ID: uuid.New(), ProjectID: project.ID, Name: "a.txt", Author: "thread", StepID: &step.ID, ThreadID: &thread.ID,
	}, []string{"threads", "Export error"}, "a")
	second := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "b.txt", Author: "owner"}, []string{"threads", "Export error"}, "b")

	if first.ParentID == nil || second.ParentID == nil || *first.ParentID != *second.ParentID {
		t.Fatalf("the files are in %v and %v", first.ParentID, second.ParentID)
	}

	all, err := c.queries.Files(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4 {
		t.Fatalf("the project has %d files and folders, want 4", len(all))
	}

	for _, folder := range all[:2] {
		if !folder.Folder || folder.Author != "thread" || folder.StepID == nil || folder.ThreadID != nil || folder.MessageID != nil || folder.Size != 0 {
			t.Errorf("folder %q: folder %v, author %q, step %v, thread %v", folder.Name, folder.Folder, folder.Author, folder.StepID, folder.ThreadID)
		}
	}

	if place := placeOf(t, c, first); place != "threads/Export error/a.txt" {
		t.Errorf("the path is %q", place)
	}

	inside := makeFolder(t, c, project, nil, "docs")
	deep := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, ParentID: &inside.ID, Name: "c.txt", Author: "owner"}, []string{"2026", "q4"}, "c")

	if place := placeOf(t, c, deep); place != "docs/2026/q4/c.txt" {
		t.Errorf("the path is %q", place)
	}
}

func TestWriteStoresARepeatedRequestOnce(t *testing.T) {
	c, project := newCore(t)

	wanted := db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "report.md", Author: "owner"}

	first := save(t, c, wanted, nil, "first")
	again := save(t, c, wanted, nil, "second and longer")

	if again.ID != first.ID || again.Name != "report.md" || again.Size != 5 {
		t.Errorf("the repeated request saved %q with %d bytes", again.Name, again.Size)
	}
	if got := stored(t, c, first); got != "first" {
		t.Errorf("stored %q", got)
	}
	if all, _ := c.queries.Files(context.Background(), project.ID); len(all) != 1 {
		t.Errorf("the project has %d files, want 1", len(all))
	}
}

func TestWriteRefusals(t *testing.T) {
	c, project := newCore(t)
	other := newProject(t, c)
	ctx := context.Background()

	file := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "chat", Author: "owner"}, nil, "x")
	foreign := makeFolder(t, c, other, nil, "docs")
	missing := uuid.New()

	cases := []struct {
		name    string
		file    db.SaveFileParams
		folders []string
		content io.Reader
		want    error
		status  int
	}{
		{name: "a name with a slash", file: db.SaveFileParams{Name: "a/b.txt"}, want: errBadName},
		{name: "an empty name", file: db.SaveFileParams{Name: "  "}, want: errBadName},
		{name: "a folder that does not exist", file: db.SaveFileParams{Name: "a.txt", ParentID: &missing}, want: errNoFolder},
		{name: "a file as the folder", file: db.SaveFileParams{Name: "a.txt", ParentID: &file.ID}, want: errNoFolder},
		{name: "a folder of another project", file: db.SaveFileParams{Name: "a.txt", ParentID: &foreign.ID}, want: errNoFolder},
		{name: "a file where a folder is needed", file: db.SaveFileParams{Name: "a.txt"}, folders: []string{"chat", "2026-12"}, status: http.StatusConflict},
		{name: "a folder name with a slash", file: db.SaveFileParams{Name: "a.txt"}, folders: []string{"memory", "a/b"}, want: errBadName},
		{name: "more bytes than the request allows", file: db.SaveFileParams{Name: "a.txt"}, content: http.MaxBytesReader(nil, io.NopCloser(strings.NewReader("too many bytes")), 4), want: errTooLarge},
	}

	for _, refused := range cases {
		refused.file.ID, refused.file.ProjectID, refused.file.Author = uuid.New(), project.ID, "owner"
		if refused.content == nil {
			refused.content = strings.NewReader("x")
		}

		_, err := c.write(ctx, refused.file, refused.folders, refused.content)

		if refused.want != nil && !errors.Is(err, refused.want) || refusalOf(err) != cmp.Or(refused.status, refusalOf(refused.want)) {
			t.Errorf("%s: %v", refused.name, err)
		}
		if _, err := os.Stat(c.filePath(project.ID, refused.file.ID)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the bytes stay on the disk: %v", refused.name, err)
		}
	}

	if all, _ := c.queries.Files(ctx, project.ID); len(all) != 1 {
		t.Errorf("the project has %d files, want 1", len(all))
	}
	if kept := onDisk(t, c, project); kept != 1 {
		t.Errorf("the disk holds the bytes of %d files, want 1", kept)
	}
}

func TestWritersWithOneIDKeepTheFileThatWasSavedFirst(t *testing.T) {
	c, project := newCore(t)
	ctx := context.Background()

	late := []struct {
		name  string
		rest  io.Reader
		fails bool
	}{
		{"the late writer ends", strings.NewReader("late and longer"), false},
		{"the late writer fails", iotest.ErrReader(io.ErrUnexpectedEOF), true},
	}

	for _, writer := range late {
		wanted := db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "report.md", Author: "owner"}

		var first db.File
		slow := &paused{content: writer.rest, before: func() { first = save(t, c, wanted, nil, "first") }}

		again, err := c.write(ctx, wanted, nil, slow)

		if writer.fails && err == nil || !writer.fails && (err != nil || again.ID != first.ID || again.Name != first.Name || again.Size != 5) {
			t.Errorf("%s: saved %q with %d bytes, %v", writer.name, again.Name, again.Size, err)
		}
		if got := stored(t, c, first); got != "first" {
			t.Errorf("%s: stored %q", writer.name, got)
		}
	}

	if all, _ := c.queries.Files(ctx, project.ID); len(all) != len(late) {
		t.Errorf("the project has %d files, want %d", len(all), len(late))
	}
	if kept := onDisk(t, c, project); kept != len(late) {
		t.Errorf("the disk holds the bytes of %d files, want %d", kept, len(late))
	}
}

func TestWriteKeepsTheFileWhenTheLookupFails(t *testing.T) {
	c, project := newCore(t)

	wanted := db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "report.md", Author: "owner"}
	first := save(t, c, wanted, nil, "first")

	ended, end := context.WithCancel(context.Background())
	end()

	if again, err := c.write(ended, wanted, nil, strings.NewReader("second")); err == nil {
		t.Errorf("a write without a database saved %q", again.Name)
	}
	if got := stored(t, c, first); got != "first" {
		t.Errorf("stored %q", got)
	}
}

func TestWriteRefusesMoreThanOneHundredMegabytes(t *testing.T) {
	if testing.Short() {
		t.Skip("This test writes 100 MB.")
	}

	c, project := newCore(t)
	ctx := context.Background()

	largest := db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "largest.bin", Author: "owner"}
	if file, err := c.write(ctx, largest, nil, io.LimitReader(endless('a'), maxFile)); err != nil || file.Size != maxFile {
		t.Errorf("a file of 100 MB: %d bytes, %v", file.Size, err)
	}

	larger := db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "larger.bin", Author: "owner"}
	if _, err := c.write(ctx, larger, nil, io.LimitReader(endless('a'), maxFile+1)); !errors.Is(err, errTooLarge) {
		t.Errorf("a file of 100 MB and one byte: %v", err)
	}
	if kept := onDisk(t, c, project); kept != 1 {
		t.Errorf("the disk holds the bytes of %d files, want 1", kept)
	}
}

func TestWritersAtTheSameTimeGetDifferentNames(t *testing.T) {
	c, project := newCore(t)
	ctx := context.Background()

	const writers = 12

	var together sync.WaitGroup
	failures := make(chan error, writers)

	for range writers {
		together.Go(func() {
			wanted := db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "image.png", Author: "owner"}
			if _, err := c.write(ctx, wanted, []string{"chat", "2026-12"}, strings.NewReader("x")); err != nil {
				failures <- err
			}
		})
	}

	together.Wait()
	close(failures)

	for err := range failures {
		t.Error(err)
	}

	all, err := c.queries.Files(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for _, file := range all {
		seen[file.Name] = true
	}

	if len(all) != writers+2 || len(seen) != writers+2 || !seen["chat"] || !seen["2026-12"] || !seen["image.png"] || !seen["image (12).png"] {
		t.Errorf("%d files and folders with %d names", len(all), len(seen))
	}
}

func TestPaths(t *testing.T) {
	c, project := newCore(t)
	other := newProject(t, c)
	ctx := context.Background()

	note := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "release.md", Author: "owner"}, []string{"memory", "2026"}, "x")
	top := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "readme.txt", Author: "owner"}, nil, "x")

	found := map[string]*uuid.UUID{
		"memory/2026/release.md":   &note.ID,
		"/memory/2026/release.md/": &note.ID,
		"readme.txt":               &top.ID,
		"memory/2026":              note.ParentID,
		"":                         nil,
		"/":                        nil,
	}

	for place, want := range found {
		file, err := c.fileAt(ctx, project.ID, place)
		if err != nil || (file == nil) != (want == nil) || file != nil && file.ID != *want {
			t.Errorf("fileAt(%q) = %v, %v, want %v", place, file, err, want)
		}
	}

	for _, place := range []string{"memory/2027", "memory//2026", "release.md", "memory/2026/release.md/more", "Memory", "../memory"} {
		if file, err := c.fileAt(ctx, project.ID, place); !errors.Is(err, errNoFile) {
			t.Errorf("fileAt(%q) = %v, %v, want no file", place, file, err)
		}
	}

	if file, err := c.fileAt(ctx, other.ID, "readme.txt"); !errors.Is(err, errNoFile) {
		t.Errorf("another project finds %v, %v", file, err)
	}

	if place := placeOf(t, c, note); place != "memory/2026/release.md" {
		t.Errorf("the path is %q", place)
	}
	if place := placeOf(t, c, top); place != "readme.txt" {
		t.Errorf("the path is %q", place)
	}
	if place, err := c.pathOf(ctx, other.ID, note.ID); !errors.Is(err, errNoFile) {
		t.Errorf("another project gets the path %q, %v", place, err)
	}
	if place, err := c.pathOf(ctx, project.ID, uuid.New()); !errors.Is(err, errNoFile) {
		t.Errorf("a file that does not exist has the path %q, %v", place, err)
	}

	foreign := makeFolder(t, c, other, nil, "secret")

	stray, err := c.queries.SaveFile(ctx, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, ParentID: &foreign.ID, Name: "stray.txt", Author: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	if place := placeOf(t, c, stray); place != "stray.txt" {
		t.Errorf("a file below a folder of another project has the path %q", place)
	}
}

func TestMove(t *testing.T) {
	c, project := newCore(t)
	other := newProject(t, c)
	ctx := context.Background()

	docs := makeFolder(t, c, project, nil, "docs")
	drafts := makeFolder(t, c, project, &docs.ID, "drafts")
	archive := makeFolder(t, c, project, nil, "archive")
	foreign := makeFolder(t, c, other, nil, "docs")

	plan := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, ParentID: &drafts.ID, Name: "plan.md", Author: "owner"}, nil, "plan")
	taken := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, ParentID: &archive.ID, Name: "plan.md", Author: "owner"}, nil, "old")
	save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, ParentID: &drafts.ID, Name: "notes.md", Author: "owner"}, nil, "notes")

	rename := func(name string) func(*db.MoveFileParams) {
		return func(place *db.MoveFileParams) { place.Name = name }
	}
	into := func(parent *uuid.UUID) func(*db.MoveFileParams) {
		return func(place *db.MoveFileParams) { place.ParentID = parent }
	}
	missing := uuid.New()

	refused := []struct {
		name string
		file uuid.UUID
		to   func(*db.MoveFileParams)
		want error
	}{
		{"a name that is taken", plan.ID, rename("notes.md"), errNameTaken},
		{"a name with a slash", plan.ID, rename("a/b.md"), errBadName},
		{"an empty name", plan.ID, rename(" "), errBadName},
		{"a folder that has the name", plan.ID, into(&archive.ID), errNameTaken},
		{"a folder that does not exist", plan.ID, into(&missing), errNoFolder},
		{"a file as the folder", plan.ID, into(&taken.ID), errNoFolder},
		{"a folder of another project", plan.ID, into(&foreign.ID), errNoFolder},
		{"a folder into itself", docs.ID, into(&docs.ID), errInside},
		{"a folder into a folder below it", docs.ID, into(&drafts.ID), errInside},
		{"a file that does not exist", missing, rename("x.md"), errNoFile},
		{"a file of another project", foreign.ID, rename("x"), errNoFile},
	}

	for _, move := range refused {
		if err := c.move(ctx, project.ID, move.file, move.to); !errors.Is(err, move.want) {
			t.Errorf("%s: %v, want %v", move.name, err, move.want)
		}
	}

	if place := placeOf(t, c, plan); place != "docs/drafts/plan.md" {
		t.Fatalf("after the refusals the path is %q", place)
	}

	steps := []struct {
		file uuid.UUID
		to   func(*db.MoveFileParams)
		want string
	}{
		{plan.ID, rename("plan.md"), "docs/drafts/plan.md"},
		{plan.ID, rename("  plan 2027.md "), "docs/drafts/plan 2027.md"},
		{plan.ID, into(&archive.ID), "archive/plan 2027.md"},
		{plan.ID, into(nil), "plan 2027.md"},
		{plan.ID, func(place *db.MoveFileParams) { place.ParentID, place.Name = &drafts.ID, "plan.md" }, "docs/drafts/plan.md"},
		{drafts.ID, into(&archive.ID), "archive/drafts/plan.md"},
		{docs.ID, into(&drafts.ID), "archive/drafts/plan.md"},
		{archive.ID, rename("old"), "old/drafts/plan.md"},
	}

	for _, step := range steps {
		if err := c.move(ctx, project.ID, step.file, step.to); err != nil {
			t.Fatalf("the move to %q: %v", step.want, err)
		}
		if place := placeOf(t, c, plan); place != step.want {
			t.Fatalf("the path is %q, want %q", place, step.want)
		}
	}

	if place := placeOf(t, c, docs); place != "old/drafts/docs" {
		t.Errorf("the path of docs is %q", place)
	}
	if got := stored(t, c, plan); got != "plan" {
		t.Errorf("stored %q", got)
	}
}

func TestPathOfEndsInACycleOfFolders(t *testing.T) {
	c, project := newCore(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	outer := makeFolder(t, c, project, nil, "outer")
	inner := makeFolder(t, c, project, &outer.ID, "inner")

	err := c.queries.MoveFile(ctx, db.MoveFileParams{ProjectID: project.ID, ID: outer.ID, ParentID: &inner.ID, Name: "outer"})
	if err != nil {
		t.Fatal(err)
	}

	if place, err := c.pathOf(ctx, project.ID, inner.ID); err != nil || place != "outer/inner" {
		t.Errorf("the path is %q, %v", place, err)
	}
}

func TestExamineFilesSetsTextOfExistingFiles(t *testing.T) {
	c, project := newCore(t)
	ctx := context.Background()

	existing := map[string]struct {
		content *string
		text    bool
	}{
		"notes":     {content: new("release on Thursday\n"), text: true},
		"photo.png": {content: new("\x89PNG\r\n\x1a\n\x00"), text: false},
		"empty":     {content: new(""), text: true},
		"lost.txt":  {text: false},
	}

	ids := map[string]uuid.UUID{}

	for name, file := range existing {
		saved, err := c.queries.SaveFile(ctx, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: name, Author: "owner"})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = saved.ID

		if file.content != nil {
			if _, err := c.store(project.ID, saved.ID, strings.NewReader(*file.content)); err != nil {
				t.Fatal(err)
			}
		}
	}

	folder := makeFolder(t, c, project, nil, "docs")
	known := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "known.txt", Author: "owner"}, nil, "\x00")

	if err := c.queries.SetFileText(ctx, db.SetFileTextParams{ID: known.ID, Text: new(true)}); err != nil {
		t.Fatal(err)
	}

	if err := c.examineFiles(ctx); err != nil {
		t.Fatal(err)
	}

	for name, file := range existing {
		saved, err := c.queries.File(ctx, db.FileParams{ProjectID: project.ID, ID: ids[name]})
		if err != nil || saved.Text == nil || *saved.Text != file.text {
			t.Errorf("%s: text is %v, %v, want %v", name, saved.Text, err, file.text)
		}
	}

	if saved, _ := c.queries.File(ctx, db.FileParams{ProjectID: project.ID, ID: folder.ID}); saved.Text != nil {
		t.Errorf("a folder has text %v", *saved.Text)
	}
	if saved, _ := c.queries.File(ctx, db.FileParams{ProjectID: project.ID, ID: known.ID}); saved.Text == nil || !*saved.Text {
		t.Errorf("an examined file was examined again")
	}
	if left, err := c.queries.UnexaminedFiles(ctx); err != nil || len(left) != 0 {
		t.Errorf("%d files are left, %v", len(left), err)
	}
}

func newCore(t *testing.T) (*Core, db.Project) {
	t.Helper()

	pool, err := db.Open(context.Background(), dbtest.Create(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	c := New(pool, events.New(), nil, nil, Config{Data: t.TempDir()})

	return c, newProject(t, c)
}

func newProject(t *testing.T, c *Core) db.Project {
	t.Helper()

	project, err := c.queries.CreateProject(context.Background(), db.CreateProjectParams{
		Name:                "Shop",
		Icon:                "cart",
		Color:               "teal",
		CoordinatorProvider: "claude",
		CoordinatorModel:    "claude-sonnet-5-6",
		CoordinatorEffort:   "medium",
	})
	if err != nil {
		t.Fatal(err)
	}

	return project
}

func newThread(t *testing.T, c *Core, project db.Project, name string) (db.Thread, db.Step) {
	t.Helper()

	ctx := context.Background()

	thread, err := c.queries.CreateThread(ctx, db.CreateThreadParams{
		ProjectID:    project.ID,
		Name:         name,
		Assignment:   "Find the cause.",
		Repositories: json.RawMessage("[]"),
	})
	if err != nil {
		t.Fatal(err)
	}

	step, err := c.queries.StartStep(ctx, db.StartStepParams{
		ProjectID: project.ID,
		ThreadID:  &thread.ID,
		Provider:  "claude",
		Model:     "claude-sonnet-5-6",
		Effort:    "medium",
		Attempt:   1,
	})
	if err != nil {
		t.Fatal(err)
	}

	return thread, step
}

func save(t *testing.T, c *Core, file db.SaveFileParams, folders []string, content string) db.File {
	t.Helper()

	saved, err := c.write(context.Background(), file, folders, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}

	return saved
}

func makeFolder(t *testing.T, c *Core, project db.Project, parent *uuid.UUID, name string) db.File {
	t.Helper()

	in := &folderInput{Project: project.ID}
	in.Body.Name, in.Body.Parent = name, parent

	out, err := c.createFolder(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}

	made, err := c.queries.File(context.Background(), db.FileParams{ProjectID: project.ID, ID: out.Body.ID})
	if err != nil {
		t.Fatal(err)
	}

	return made
}

func stored(t *testing.T, c *Core, file db.File) string {
	t.Helper()

	content, err := os.ReadFile(c.filePath(file.ProjectID, file.ID))
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func onDisk(t *testing.T, c *Core, project db.Project) int {
	t.Helper()

	kept, err := os.ReadDir(filepath.Dir(c.filePath(project.ID, uuid.Nil())))
	if err != nil {
		t.Fatal(err)
	}

	return len(kept)
}

func placeOf(t *testing.T, c *Core, file db.File) string {
	t.Helper()

	place, err := c.pathOf(context.Background(), file.ProjectID, file.ID)
	if err != nil {
		t.Fatal(err)
	}

	return place
}

func refusalOf(err error) int {
	var refused interface{ GetStatus() int }
	if errors.As(err, &refused) {
		return refused.GetStatus()
	}

	return 0
}

func (p *paused) Read(data []byte) (int, error) {
	if before := p.before; before != nil {
		p.before = nil
		before()
	}

	return p.content.Read(data)
}

func (b endless) Read(data []byte) (int, error) {
	for i := range data {
		data[i] = byte(b)
	}

	return len(data), nil
}
