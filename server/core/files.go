package core

import (
	"cmp"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/db"
)

const maxFile = 100 << 20

type File struct {
	ID        uuid.UUID  `json:"id"`
	Parent    *uuid.UUID `json:"parent" doc:"Folder that holds the file. Null at the top level."`
	Folder    bool       `json:"folder"`
	Name      string     `json:"name"`
	Size      int64      `json:"size"`
	MediaType string     `json:"mediaType"`
	Message   *uuid.UUID `json:"message" doc:"Message that the file was sent with"`
	Thread    *uuid.UUID `json:"thread" doc:"Thread that delivered the file"`
	At        time.Time  `json:"at"`
}

type fileOutput struct {
	Body File
}

type folderInput struct {
	Project uuid.UUID `path:"project"`
	Body    struct {
		Name   string     `json:"name" minLength:"1" maxLength:"200"`
		Parent *uuid.UUID `json:"parent,omitempty"`
	}
}

type renameFileInput struct {
	Project uuid.UUID `path:"project"`
	File    uuid.UUID `path:"file"`
	Body    struct {
		Name string `json:"name" minLength:"1" maxLength:"200"`
	}
}

type fileID struct {
	Project uuid.UUID `path:"project"`
	File    uuid.UUID `path:"file"`
}

func (c *Core) registerFiles(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "create-folder",
		Method:      http.MethodPost,
		Path:        "/api/projects/{project}/folders",
		Summary:     "Create an empty folder in the project files",
	}, c.createFolder)

	huma.Register(api, huma.Operation{
		OperationID:   "rename-file",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/files/{file}/name",
		Summary:       "Rename a file or a folder",
		DefaultStatus: http.StatusNoContent,
	}, c.renameFile)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-file",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}/files/{file}",
		Summary:       "Delete a file, or a folder with its contents",
		DefaultStatus: http.StatusNoContent,
	}, c.deleteFile)
}

func (c *Core) createFolder(ctx context.Context, in *folderInput) (*fileOutput, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	folder := db.SaveFileParams{
		ID:        uuid.New(),
		ProjectID: in.Project,
		ParentID:  in.Body.Parent,
		Folder:    true,
		Name:      strings.TrimSpace(in.Body.Name),
	}
	if _, err := c.queries.SaveFile(ctx, folder); err != nil {
		return nil, err
	}

	c.refreshFiles(ctx, in.Project)
	c.events.Changed(path(in.Project, "/context"))

	file, err := c.queries.File(ctx, db.FileParams{ProjectID: in.Project, ID: folder.ID})
	return &fileOutput{Body: presentFile(file)}, err
}

func (c *Core) renameFile(ctx context.Context, in *renameFileInput) (*struct{}, error) {
	renamed, err := c.queries.RenameFile(ctx, db.RenameFileParams{
		ProjectID: in.Project,
		ID:        in.File,
		Name:      strings.TrimSpace(in.Body.Name),
	})
	if err == nil && renamed > 0 {
		c.refreshFiles(ctx, in.Project)
	}

	return c.changedKnowledge(in.Project, renamed, err)
}

func (c *Core) deleteFile(ctx context.Context, in *fileID) (*struct{}, error) {
	if err := c.removeFile(ctx, in.Project, in.File); err != nil {
		return nil, err
	}

	c.refreshFiles(ctx, in.Project)
	c.events.Changed(path(in.Project, "/context"))
	return nil, nil
}

func (c *Core) removeFile(ctx context.Context, project, file uuid.UUID) error {
	changing := c.trees.of(project)
	changing.Lock()
	defer changing.Unlock()

	removed, err := c.queries.DeleteFile(ctx, db.DeleteFileParams{ProjectID: project, ID: file})
	for _, content := range removed {
		os.Remove(c.filePath(project, content))
	}

	return err
}

func (c *Core) upload(w http.ResponseWriter, r *http.Request) {
	project, file, err := fileIDs(r)
	if err != nil {
		http.Error(w, "This address is not valid.", http.StatusNotFound)
		return
	}

	query := r.URL.Query()
	params := db.SaveFileParams{
		ID:        file,
		ProjectID: project,
		ParentID:  optionalID(query.Get("parent")),
		Name:      cmp.Or(strings.TrimSpace(query.Get("name")), "file"),
		MediaType: cmp.Or(r.Header.Get("Content-Type"), mime.TypeByExtension(filepath.Ext(query.Get("name")))),
		MessageID: optionalID(query.Get("message")),
		ThreadID:  optionalID(query.Get("thread")),
	}

	params.Size, err = c.store(project, file, http.MaxBytesReader(w, r.Body, maxFile))

	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		http.Error(w, "This file is too large. One file can be 100 MB at most.", http.StatusRequestEntityTooLarge)
		return
	}
	if err == nil {
		_, err = c.queries.SaveFile(r.Context(), params)
	}
	if err != nil {
		os.Remove(c.filePath(project, file))
		http.Error(w, "The server could not save the file.", http.StatusInternalServerError)
		return
	}

	c.refreshFiles(r.Context(), project)
	c.events.Changed(path(project, "/context"))
	w.WriteHeader(http.StatusNoContent)
}

func (c *Core) download(w http.ResponseWriter, r *http.Request) {
	project, id, err := fileIDs(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	file, err := c.queries.File(r.Context(), db.FileParams{ProjectID: project, ID: id})
	if errors.Is(err, pgx.ErrNoRows) || file.Folder {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "The server could not read the file.", http.StatusInternalServerError)
		return
	}

	disposition := "attachment"
	if strings.HasPrefix(file.MediaType, "image/") {
		disposition = "inline"
	}

	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": file.Name}))
	w.Header().Set("Content-Type", cmp.Or(file.MediaType, "application/octet-stream"))

	http.ServeFile(w, r, c.filePath(project, id))
}

func (c *Core) store(project, file uuid.UUID, content io.Reader) (int64, error) {
	target := c.filePath(project, file)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}

	stored, err := os.Create(target)
	if err != nil {
		return 0, err
	}
	defer stored.Close()

	return io.Copy(stored, content)
}

func (c *Core) filePath(project, file uuid.UUID) string {
	return filepath.Join(c.config.Data, "projects", project.String(), "files", file.String())
}

func fileIDs(r *http.Request) (project, file uuid.UUID, err error) {
	project, err = uuid.Parse(r.PathValue("project"))
	if err != nil {
		return
	}

	file, err = uuid.Parse(r.PathValue("file"))
	return
}

func optionalID(text string) *uuid.UUID {
	id, err := uuid.Parse(text)
	if err != nil {
		return nil
	}

	return &id
}

func presentFiles(rows []db.File) []File {
	files := make([]File, len(rows))
	for i, row := range rows {
		files[i] = presentFile(row)
	}

	return files
}

func presentFile(row db.File) File {
	return File{
		ID:        row.ID,
		Parent:    row.ParentID,
		Folder:    row.Folder,
		Name:      row.Name,
		Size:      row.Size,
		MediaType: row.MediaType,
		Message:   row.MessageID,
		Thread:    row.ThreadID,
		At:        row.CreatedAt,
	}
}
