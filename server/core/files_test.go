package core

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/azrila-com/zehin-ai/server/db"
)

func TestUploadPlacesADirectUploadAndAChatAttachment(t *testing.T) {
	c, project := newCore(t)
	thread, _ := newThread(t, c, project, "Export error")
	ctx := context.Background()

	mux := http.NewServeMux()
	c.Mount(mux)

	docs := makeFolder(t, c, project, nil, "docs")
	message := uuid.New()
	month := chatFolder(time.Now().UTC())[1]

	uploads := []struct {
		query   url.Values
		content string
		place   string
		message *uuid.UUID
		thread  *uuid.UUID
		text    bool
	}{
		{query: url.Values{"name": {"logo.png"}}, content: "\x89PNG\x00", place: "logo.png"},
		{query: url.Values{"name": {"logo.png"}}, content: "\x89PNG\x00", place: "logo (2).png"},
		{query: url.Values{"name": {"plan.md"}, "parent": {docs.ID.String()}}, content: "# Plan\n", place: "docs/plan.md", text: true},
		{query: url.Values{}, content: "x", place: "file", text: true},
		{query: url.Values{"name": {"photo.png"}, "message": {message.String()}}, content: "\x89PNG\x00", place: "chat/" + month + "/photo.png", message: &message},
		{query: url.Values{"name": {"photo.png"}, "message": {message.String()}, "parent": {docs.ID.String()}}, content: "\x89PNG\x00", place: "chat/" + month + "/photo (2).png", message: &message},
		{query: url.Values{"name": {"log.txt"}, "message": {message.String()}, "thread": {thread.ID.String()}}, content: "line\n", place: "chat/" + month + "/log.txt", message: &message, thread: &thread.ID, text: true},
	}

	for _, upload := range uploads {
		id := uuid.New()

		response := put(mux, project.ID, id, upload.query, upload.content)
		if response.Code != http.StatusNoContent {
			t.Fatalf("%s: status %d, %s", upload.place, response.Code, response.Body)
		}

		file, err := c.queries.File(ctx, db.FileParams{ProjectID: project.ID, ID: id})
		if err != nil {
			t.Fatalf("%s: %v", upload.place, err)
		}

		if place := placeOf(t, c, file); place != upload.place {
			t.Errorf("the path is %q, want %q", place, upload.place)
		}
		if file.Author != "owner" || file.StepID != nil || file.Size != int64(len(upload.content)) || file.Text == nil || *file.Text != upload.text {
			t.Errorf("%s: author %q, step %v, size %d, text %v", upload.place, file.Author, file.StepID, file.Size, file.Text)
		}
		if !same(file.MessageID, upload.message) || !same(file.ThreadID, upload.thread) {
			t.Errorf("%s: message %v, thread %v", upload.place, file.MessageID, file.ThreadID)
		}

		content := httptest.NewRecorder()
		mux.ServeHTTP(content, httptest.NewRequest(http.MethodGet, "/api/projects/"+project.ID.String()+"/files/"+id.String()+"/content", nil))

		if content.Code != http.StatusOK || content.Body.String() != upload.content {
			t.Errorf("%s: the download answers %d with %q", upload.place, content.Code, content.Body)
		}
	}

	attached, err := c.queries.MessageFiles(ctx, []uuid.UUID{message})
	if err != nil || len(attached) != 3 {
		t.Errorf("the message has %d files, %v", len(attached), err)
	}

	chat, err := c.fileAt(ctx, project.ID, "chat/"+month)
	if err != nil || chat == nil || !chat.Folder || chat.Author != "owner" || chat.MessageID != nil || chat.ThreadID != nil {
		t.Errorf("the folder of Chat is %+v, %v", chat, err)
	}
}

func TestUploadRefusals(t *testing.T) {
	c, project := newCore(t)
	ctx := context.Background()

	mux := http.NewServeMux()
	c.Mount(mux)

	existing := uuid.New()
	if response := put(mux, project.ID, existing, url.Values{"name": {"report.md"}}, "first"); response.Code != http.StatusNoContent {
		t.Fatalf("status %d", response.Code)
	}

	refusals := []struct {
		name    string
		project uuid.UUID
		id      uuid.UUID
		query   url.Values
		status  int
		body    string
	}{
		{"a name with a slash", project.ID, uuid.New(), url.Values{"name": {"a/b.md"}}, http.StatusUnprocessableEntity, errBadName.Error()},
		{"a name that is too long", project.ID, uuid.New(), url.Values{"name": {strings.Repeat("a", maxName+1)}}, http.StatusUnprocessableEntity, errBadName.Error()},
		{"a folder that does not exist", project.ID, uuid.New(), url.Values{"name": {"a.md"}, "parent": {uuid.New().String()}}, http.StatusNotFound, errNoFolder.Error()},
		{"a file as the folder", project.ID, uuid.New(), url.Values{"name": {"a.md"}, "parent": {existing.String()}}, http.StatusNotFound, errNoFolder.Error()},
		{"a project that does not exist", uuid.New(), uuid.New(), url.Values{"name": {"a.md"}}, http.StatusInternalServerError, "The server could not save the file."},
	}

	for _, refused := range refusals {
		response := put(mux, refused.project, refused.id, refused.query, "x")

		if response.Code != refused.status || strings.TrimSpace(response.Body.String()) != refused.body {
			t.Errorf("%s: status %d, %q", refused.name, response.Code, response.Body)
		}
		if _, err := os.Stat(c.filePath(refused.project, refused.id)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the bytes stay on the disk: %v", refused.name, err)
		}
	}

	if response := put(mux, project.ID, existing, url.Values{"name": {"other.md"}}, "second"); response.Code != http.StatusNoContent {
		t.Errorf("a repeated upload answers %d", response.Code)
	}

	all, err := c.queries.Files(ctx, project.ID)
	if err != nil || len(all) != 1 || all[0].Name != "report.md" || stored(t, c, all[0]) != "first" {
		t.Errorf("the project has %d files, %v", len(all), err)
	}

	wrong := httptest.NewRecorder()
	mux.ServeHTTP(wrong, httptest.NewRequest(http.MethodPut, "/api/projects/"+project.ID.String()+"/files/not-an-id", strings.NewReader("x")))

	if wrong.Code != http.StatusNotFound {
		t.Errorf("an address without an id answers %d", wrong.Code)
	}
}

func TestListFiles(t *testing.T) {
	c, project := newCore(t)
	thread, step := newThread(t, c, project, "Export error")
	ctx := context.Background()

	save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "zebra.txt", Author: "owner"}, nil, "z")
	save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "apple.txt", Author: "owner"}, nil, "a")
	report := save(t, c, db.SaveFileParams{
		ID: uuid.New(), ProjectID: project.ID, Name: "report.md", MediaType: "text/markdown", Author: "thread", StepID: &step.ID, ThreadID: &thread.ID,
	}, threadFolder(thread), "# Report\n")
	makeFolder(t, c, project, nil, "memory")

	top, err := c.listFiles(ctx, &listFilesInput{Project: project.ID})
	if err != nil {
		t.Fatal(err)
	}

	if top.Body.Folder != nil || top.Body.Path != "" {
		t.Errorf("the top level is folder %v with the path %q", top.Body.Folder, top.Body.Path)
	}
	if got := namesOf(top.Body.Files); !slices.Equal(got, []string{"memory", "threads", "apple.txt", "zebra.txt"}) {
		t.Errorf("the top level lists %q", got)
	}

	for _, place := range []string{"threads/Export error", "/threads/Export error/"} {
		inside, err := c.listFiles(ctx, &listFilesInput{Project: project.ID, Path: place})
		if err != nil {
			t.Fatal(err)
		}

		if !same(inside.Body.Folder, report.ParentID) || inside.Body.Path != "threads/Export error" || len(inside.Body.Files) != 1 {
			t.Fatalf("%q is folder %v with the path %q and %d files", place, inside.Body.Folder, inside.Body.Path, len(inside.Body.Files))
		}

		listed := inside.Body.Files[0]
		if listed.ID != report.ID || listed.Name != "report.md" || listed.Folder || listed.Size != 9 || listed.MediaType != "text/markdown" || !same(listed.Parent, report.ParentID) {
			t.Errorf("%q lists %+v", place, listed)
		}
		if !listed.Text || listed.Author != "thread" || !same(listed.Step, &step.ID) || !same(listed.Thread, &thread.ID) || listed.Message != nil || !listed.At.Equal(report.CreatedAt) {
			t.Errorf("%q lists %+v", place, listed)
		}
	}

	empty, err := c.listFiles(ctx, &listFilesInput{Project: project.ID, Path: "memory"})
	if err != nil || empty.Body.Files == nil || len(empty.Body.Files) != 0 {
		t.Errorf("an empty folder lists %v, %v", empty, err)
	}

	for _, place := range []string{"nothing", "apple.txt", "threads/Export error/report.md", "memory/2026"} {
		if listing, err := c.listFiles(ctx, &listFilesInput{Project: project.ID, Path: place}); !errors.Is(err, errNoFolder) {
			t.Errorf("%q lists %v, %v", place, listing, err)
		}
	}

	if listing, err := c.listFiles(ctx, &listFilesInput{Project: uuid.New()}); refusalOf(err) != http.StatusNotFound {
		t.Errorf("a project that does not exist lists %v, %v", listing, err)
	}
}

func TestFilesAPI(t *testing.T) {
	c, project := newCore(t)

	mux := http.NewServeMux()
	settings := huma.DefaultConfig("Zehin AI", "test")
	settings.CreateHooks = nil

	c.registerFiles(humago.New(mux, settings))
	c.Mount(mux)

	files := "/api/projects/" + project.ID.String() + "/files"
	folders := "/api/projects/" + project.ID.String() + "/folders"

	if status, body := send(mux, http.MethodGet, files, ""); status != http.StatusOK || body != `{"folder":null,"path":"","files":[]}` {
		t.Fatalf("an empty project lists %d, %s", status, body)
	}

	docs := answer[File](t, mux, http.MethodPost, folders, `{"name":"docs"}`)
	again := answer[File](t, mux, http.MethodPost, folders, `{"name":" docs "}`)
	old := answer[File](t, mux, http.MethodPost, folders, `{"name":"old","parent":"`+docs.ID.String()+`"}`)

	if !docs.Folder || docs.Name != "docs" || docs.Parent != nil || docs.Author != "owner" || again.ID != docs.ID || !same(old.Parent, &docs.ID) {
		t.Fatalf("created %+v, then %+v, then %+v", docs, again, old)
	}

	plan, notes := uuid.New(), uuid.New()

	if response := put(mux, project.ID, plan, url.Values{"name": {"plan.md"}, "parent": {old.ID.String()}}, "# Plan\n"); response.Code != http.StatusNoContent {
		t.Fatalf("status %d", response.Code)
	}
	if response := put(mux, project.ID, notes, url.Values{"name": {"plan.md"}}, "notes"); response.Code != http.StatusNoContent {
		t.Fatalf("status %d", response.Code)
	}

	of := func(id uuid.UUID, part string) string { return files + "/" + id.String() + "/" + part }
	into := func(id uuid.UUID) string { return `{"parent":"` + id.String() + `"}` }

	requests := []struct {
		name    string
		method  string
		address string
		body    string
		status  int
		detail  string
	}{
		{"a folder that does not exist", http.MethodGet, files + "?path=nothing", "", http.StatusNotFound, errNoFolder.Error()},
		{"a file as the folder", http.MethodGet, files + "?path=docs/old/plan.md", "", http.StatusNotFound, errNoFolder.Error()},
		{"a project that does not exist", http.MethodGet, "/api/projects/" + uuid.New().String() + "/files", "", http.StatusNotFound, "This project does not exist."},
		{"a move without a target", http.MethodPut, of(plan, "parent"), `{}`, http.StatusUnprocessableEntity, ""},
		{"a move to something that is not an id", http.MethodPut, of(plan, "parent"), `{"parent":"docs"}`, http.StatusUnprocessableEntity, ""},
		{"a move to a folder that does not exist", http.MethodPut, of(plan, "parent"), into(uuid.New()), http.StatusNotFound, errNoFolder.Error()},
		{"a move into a file", http.MethodPut, of(plan, "parent"), into(notes), http.StatusNotFound, errNoFolder.Error()},
		{"a move of a folder into itself", http.MethodPut, of(docs.ID, "parent"), into(docs.ID), http.StatusConflict, errInside.Error()},
		{"a move of a folder into a folder inside it", http.MethodPut, of(docs.ID, "parent"), into(old.ID), http.StatusConflict, errInside.Error()},
		{"a move to a folder that has this name", http.MethodPut, of(plan, "parent"), `{"parent":null}`, http.StatusConflict, errNameTaken.Error()},
		{"a move of a file that does not exist", http.MethodPut, of(uuid.New(), "parent"), `{"parent":null}`, http.StatusNotFound, errNoFile.Error()},
		{"a name with a slash", http.MethodPut, of(plan, "name"), `{"name":"a/b"}`, http.StatusUnprocessableEntity, errBadName.Error()},
		{"an empty name", http.MethodPut, of(plan, "name"), `{"name":""}`, http.StatusUnprocessableEntity, ""},
		{"a folder with a slash in its name", http.MethodPost, folders, `{"name":"a/b"}`, http.StatusUnprocessableEntity, errBadName.Error()},
		{"a rename", http.MethodPut, of(plan, "name"), `{"name":"plan 2027.md"}`, http.StatusNoContent, ""},
		{"a move to the top level", http.MethodPut, of(plan, "parent"), `{"parent":null}`, http.StatusNoContent, ""},
		{"a name that is taken", http.MethodPut, of(plan, "name"), `{"name":"plan.md"}`, http.StatusConflict, errNameTaken.Error()},
		{"a move of a folder", http.MethodPut, of(old.ID, "parent"), `{"parent":null}`, http.StatusNoContent, ""},
		{"a move into a folder", http.MethodPut, of(plan, "parent"), into(old.ID), http.StatusNoContent, ""},
	}

	for _, sent := range requests {
		status, body := send(mux, sent.method, sent.address, sent.body)

		var problem struct {
			Detail string `json:"detail"`
		}
		json.Unmarshal([]byte(body), &problem)

		if status != sent.status || sent.detail != "" && problem.Detail != sent.detail {
			t.Errorf("%s: status %d, %s", sent.name, status, body)
		}
	}

	inside := answer[Listing](t, mux, http.MethodGet, files+"?path=old", "")
	if !same(inside.Folder, &old.ID) || inside.Path != "old" || len(inside.Files) != 1 {
		t.Fatalf("the folder lists %+v", inside)
	}

	listed := inside.Files[0]
	if listed.ID != plan || listed.Name != "plan 2027.md" || !same(listed.Parent, &old.ID) || listed.Size != 7 || !listed.Text || listed.Author != "owner" || listed.Step != nil {
		t.Errorf("the folder lists %+v", listed)
	}

	if status, _ := send(mux, http.MethodDelete, files+"/"+old.ID.String(), ""); status != http.StatusNoContent {
		t.Errorf("the delete answers %d", status)
	}

	if top := answer[Listing](t, mux, http.MethodGet, files, ""); !slices.Equal(namesOf(top.Files), []string{"docs", "plan.md"}) {
		t.Errorf("the top level lists %q", namesOf(top.Files))
	}
}

func TestCreateFolderReturnsAnExistingFolder(t *testing.T) {
	c, project := newCore(t)
	ctx := context.Background()

	create := func(name string, parent *uuid.UUID) (File, error) {
		in := &folderInput{Project: project.ID}
		in.Body.Name, in.Body.Parent = name, parent

		out, err := c.createFolder(ctx, in)
		if err != nil {
			return File{}, err
		}

		return out.Body, nil
	}

	docs, err := create("  docs ", nil)
	if err != nil || docs.Name != "docs" || !docs.Folder || docs.Parent != nil || docs.Author != "owner" || docs.Text {
		t.Fatalf("created %+v, %v", docs, err)
	}

	if again, err := create("docs", nil); err != nil || again.ID != docs.ID {
		t.Errorf("the second request created %+v, %v", again, err)
	}

	inside, err := create("docs", &docs.ID)
	if err != nil || inside.ID == docs.ID || !same(inside.Parent, &docs.ID) {
		t.Errorf("created %+v in docs, %v", inside, err)
	}

	file := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "notes", Author: "owner"}, nil, "x")
	missing := uuid.New()

	if _, err := create("notes", nil); refusalOf(err) != http.StatusConflict {
		t.Errorf("a folder with the name of a file: %v", err)
	}
	if _, err := create("a/b", nil); !errors.Is(err, errBadName) {
		t.Errorf("a folder with a slash in its name: %v", err)
	}
	if _, err := create("x", &missing); !errors.Is(err, errNoFolder) {
		t.Errorf("a folder in a folder that does not exist: %v", err)
	}
	if _, err := create("x", &file.ID); !errors.Is(err, errNoFolder) {
		t.Errorf("a folder in a file: %v", err)
	}

	if all, _ := c.queries.Files(ctx, project.ID); len(all) != 3 {
		t.Errorf("the project has %d files and folders, want 3", len(all))
	}
}

func TestRenameMoveAndDeleteFile(t *testing.T) {
	c, project := newCore(t)
	ctx := context.Background()

	docs := makeFolder(t, c, project, nil, "docs")
	old := makeFolder(t, c, project, &docs.ID, "old")
	plan := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, ParentID: &old.ID, Name: "plan.md", Author: "owner"}, nil, "plan")
	kept := save(t, c, db.SaveFileParams{ID: uuid.New(), ProjectID: project.ID, Name: "kept.md", Author: "owner"}, nil, "kept")

	rename := &renameFileInput{Project: project.ID, File: plan.ID}
	rename.Body.Name = "plan 2027.md"

	if _, err := c.renameFile(ctx, rename); err != nil {
		t.Fatal(err)
	}

	move := &moveFileInput{Project: project.ID, File: old.ID}
	if _, err := c.moveFile(ctx, move); err != nil {
		t.Fatal(err)
	}

	if place := placeOf(t, c, plan); place != "old/plan 2027.md" {
		t.Errorf("the path is %q", place)
	}

	move.Body.Parent = &docs.ID
	if _, err := c.moveFile(ctx, move); err != nil {
		t.Fatal(err)
	}

	rename.Body.Name = "a/b"
	if _, err := c.renameFile(ctx, rename); !errors.Is(err, errBadName) {
		t.Errorf("a name with a slash: %v", err)
	}

	if place := placeOf(t, c, plan); place != "docs/old/plan 2027.md" {
		t.Errorf("the path is %q", place)
	}

	if _, err := c.deleteFile(ctx, &fileID{Project: project.ID, File: docs.ID}); err != nil {
		t.Fatal(err)
	}

	all, err := c.queries.Files(ctx, project.ID)
	if err != nil || len(all) != 1 || all[0].ID != kept.ID {
		t.Errorf("%d files are left, %v", len(all), err)
	}
	if _, err := os.Stat(c.filePath(project.ID, plan.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the bytes of a deleted file stay on the disk: %v", err)
	}
	if got := stored(t, c, kept); got != "kept" {
		t.Errorf("stored %q", got)
	}
}

func TestDeliverArchivePlacesTheFileInTheFolderOfTheThread(t *testing.T) {
	c, project := newCore(t)
	thread, step := newThread(t, c, project, "Fix CI/CD")
	ctx := context.Background()

	r := &run{subject: subject{conv: conversation{project: project.ID, thread: &thread.ID}, project: project, thread: &thread}, step: step}

	answer, err := c.deliverArchive(ctx, r, "report.md", archive(t, tar.Header{Name: "report.md", Typeflag: tar.TypeReg}, "# Report\n"))
	if err != nil {
		t.Fatal(err)
	}

	report, err := c.fileAt(ctx, project.ID, "threads/Fix CI-CD/report.md")
	if err != nil || report == nil {
		t.Fatalf("the file is not at its path: %v", err)
	}

	if report.Author != "thread" || !same(report.StepID, &step.ID) || !same(report.ThreadID, &thread.ID) || report.MessageID != nil {
		t.Errorf("author %q, step %v, thread %v, message %v", report.Author, report.StepID, report.ThreadID, report.MessageID)
	}
	if report.Size != 9 || report.Text == nil || !*report.Text || stored(t, c, *report) != "# Report\n" {
		t.Errorf("size %d, text %v", report.Size, report.Text)
	}

	link := "[report.md](/api/projects/" + project.ID.String() + "/files/" + report.ID.String() + "/content)"
	for _, part := range []string{"Its path is threads/Fix CI-CD/report.md.", "Its id is " + report.ID.String() + ".", " " + link} {
		if !strings.Contains(answer, part) {
			t.Errorf("the answer %q has no %q", answer, part)
		}
	}

	again, err := c.deliverArchive(ctx, r, "report.md", archive(t, tar.Header{Name: "report.md", Typeflag: tar.TypeReg}, "# Report 2\n"))
	if err != nil || !strings.Contains(again, "Its path is threads/Fix CI-CD/report (2).md.") || !strings.Contains(again, "[report (2).md](") {
		t.Errorf("the second delivery answers %q, %v", again, err)
	}

	picture, err := c.deliverArchive(ctx, r, "screen.png", archive(t, tar.Header{Name: "screen.png", Typeflag: tar.TypeReg}, "\x89PNG\x00"))
	if err != nil || !strings.Contains(picture, " ![screen.png](") {
		t.Errorf("the delivery of a picture answers %q, %v", picture, err)
	}

	refused := []struct {
		name    string
		content *bytes.Buffer
		want    string
	}{
		{"a folder", archive(t, tar.Header{Name: "out/", Typeflag: tar.TypeDir}, ""), "give the path of one file, not of a folder"},
		{"nothing", bytes.NewBuffer(nil), "give the path of one file, not of a folder"},
		{"a file of 101 MB", header(t, tar.Header{Name: "large.bin", Typeflag: tar.TypeReg, Size: 101 << 20}), "one file can be 100 MB at most"},
	}

	for _, delivery := range refused {
		if answer, err := c.deliverArchive(ctx, r, "x", delivery.content); err == nil || err.Error() != delivery.want {
			t.Errorf("%s: %q, %v", delivery.name, answer, err)
		}
	}

	if _, err := c.deliverArchive(ctx, r, "..", archive(t, tar.Header{Name: "..", Typeflag: tar.TypeReg}, "x")); !errors.Is(err, errBadName) {
		t.Errorf("a file with the name ..: %v", err)
	}

	inside, err := c.listFiles(ctx, &listFilesInput{Project: project.ID, Path: "threads/Fix CI-CD"})
	if err != nil || !slices.Equal(namesOf(inside.Body.Files), []string{"report (2).md", "report.md", "screen.png"}) {
		t.Errorf("the folder of the thread lists %v, %v", inside, err)
	}
}

func TestEveryWriterUpdatesTheFilesFolder(t *testing.T) {
	c, project := newCore(t)
	thread, step := newThread(t, c, project, "Export error")
	ctx := context.Background()

	tree := c.treeFolder(project.ID)
	month := chatFolder(time.Now().UTC())[1]

	mux := http.NewServeMux()
	c.Mount(mux)

	plan := uuid.New()

	uploads := []struct {
		id      uuid.UUID
		query   url.Values
		content string
	}{
		{plan, url.Values{"name": {"plan.md"}}, "plan"},
		{uuid.New(), url.Values{"name": {"plan.md"}}, "second"},
		{uuid.New(), url.Values{"name": {"photo.png"}, "message": {uuid.New().String()}}, "png"},
	}

	for _, upload := range uploads {
		if answer := put(mux, project.ID, upload.id, upload.query, upload.content); answer.Code != http.StatusNoContent {
			t.Fatalf("the upload of %s answered %d: %s", upload.query.Get("name"), answer.Code, answer.Body)
		}
	}

	r := &run{subject: subject{conv: conversation{project: project.ID, thread: &thread.ID}, project: project, thread: &thread}, step: step}
	if _, err := c.deliverArchive(ctx, r, "report.md", archive(t, tar.Header{Name: "report.md", Typeflag: tar.TypeReg}, "report")); err != nil {
		t.Fatal(err)
	}

	folder := &folderInput{Project: project.ID}
	folder.Body.Name = "docs"

	docs, err := c.createFolder(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}

	want := "chat/ chat/" + month + "/ chat/" + month + "/photo.png=png docs/ plan (2).md=second plan.md=plan threads/ threads/Export error/ threads/Export error/report.md=report"
	if have := held(t, tree); have != want {
		t.Errorf("after the uploads, the delivery and the new folder the folder holds %q, want %q", have, want)
	}

	rename := &renameFileInput{Project: project.ID, File: plan}
	rename.Body.Name = "plan 2027.md"

	if _, err := c.renameFile(ctx, rename); err != nil {
		t.Fatal(err)
	}

	move := &moveFileInput{Project: project.ID, File: plan}
	move.Body.Parent = &docs.Body.ID

	if _, err := c.moveFile(ctx, move); err != nil {
		t.Fatal(err)
	}

	threads, err := c.fileAt(ctx, project.ID, "threads")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.deleteFile(ctx, &fileID{Project: project.ID, File: threads.ID}); err != nil {
		t.Fatal(err)
	}

	want = "chat/ chat/" + month + "/ chat/" + month + "/photo.png=png docs/ docs/plan 2027.md=plan plan (2).md=second"
	if have := held(t, tree); have != want {
		t.Errorf("after the rename, the move and the delete the folder holds %q, want %q", have, want)
	}
}

func TestRenderGivesThePathOfAnAttachedFile(t *testing.T) {
	c, project := newCore(t)
	ctx := context.Background()

	mux := http.NewServeMux()
	c.Mount(mux)

	message := db.SaveMessageParams{
		ID:        uuid.New(),
		ProjectID: project.ID,
		Author:    "owner",
		Body:      "Here is the log.",
		Quotes:    json.RawMessage("[]"),
		Mentions:  json.RawMessage("[]"),
	}

	file := uuid.New()
	if response := put(mux, project.ID, file, url.Values{"name": {"server.log"}, "message": {message.ID.String()}}, "line\n"); response.Code != http.StatusNoContent {
		t.Fatalf("status %d", response.Code)
	}

	if _, err := c.queries.SaveMessage(ctx, message); err != nil {
		t.Fatal(err)
	}

	saved, err := c.queries.Message(ctx, message.ID)
	if err != nil {
		t.Fatal(err)
	}

	want := `[Attached file "server.log", path chat/` + chatFolder(time.Now().UTC())[1] + `/server.log, id ` + file.String() + `, text/plain, 5 bytes. Open it with read_file.]`
	if got := c.render(ctx, saved); !strings.Contains(got, want) {
		t.Errorf("the message reads %q, want %q in it", got, want)
	}
}

func put(mux *http.ServeMux, project, id uuid.UUID, query url.Values, content string) *httptest.ResponseRecorder {
	address := "/api/projects/" + project.String() + "/files/" + id.String() + "?" + query.Encode()

	request := httptest.NewRequest(http.MethodPut, address, strings.NewReader(content))
	request.Header.Set("Content-Type", "text/plain")

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	return response
}

func send(mux *http.ServeMux, method, address, body string) (int, string) {
	sent := httptest.NewRequest(method, address, strings.NewReader(body))
	sent.Header.Set("Content-Type", "application/json")

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, sent)

	return response.Code, strings.TrimSpace(response.Body.String())
}

func answer[T any](t *testing.T, mux *http.ServeMux, method, address, body string) T {
	t.Helper()

	var answered T

	status, content := send(mux, method, address, body)
	if err := json.Unmarshal([]byte(content), &answered); status != http.StatusOK || err != nil {
		t.Fatalf("%s %s: status %d, %s, %v", method, address, status, content, err)
	}

	return answered
}

func archive(t *testing.T, entry tar.Header, content string) *bytes.Buffer {
	t.Helper()

	entry.Size = int64(len(content))
	packed := header(t, entry)

	packed.WriteString(content)
	packed.Write(make([]byte, 1024))

	return packed
}

func header(t *testing.T, entry tar.Header) *bytes.Buffer {
	t.Helper()

	packed := &bytes.Buffer{}
	if err := tar.NewWriter(packed).WriteHeader(&entry); err != nil {
		t.Fatal(err)
	}

	return packed
}

func namesOf(files []File) []string {
	listed := make([]string, len(files))
	for i, file := range files {
		listed[i] = file.Name
	}

	return listed
}

func same(first, second *uuid.UUID) bool {
	if first == nil || second == nil {
		return first == second
	}

	return *first == *second
}
