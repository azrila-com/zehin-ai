package core

import (
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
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

type File struct {
	ID        uuid.UUID  `json:"id"`
	Parent    *uuid.UUID `json:"parent" doc:"Folder that holds the file. Null at the top level."`
	Folder    bool       `json:"folder"`
	Name      string     `json:"name" doc:"Unique in its folder"`
	Size      int64      `json:"size"`
	MediaType string     `json:"mediaType"`
	Text      bool       `json:"text" doc:"True when the content reads as text"`
	Author    string     `json:"author" enum:"owner,coordinator,thread" doc:"Who wrote the file"`
	Step      *uuid.UUID `json:"step" doc:"Step that wrote the file. Null for a file of the owner."`
	Message   *uuid.UUID `json:"message" doc:"Message that the file was sent with"`
	Thread    *uuid.UUID `json:"thread" doc:"Thread that delivered the file"`
	At        time.Time  `json:"at"`
}

type Listing struct {
	Folder *uuid.UUID `json:"folder" doc:"Id of the listed folder. Null at the top level."`
	Path   string     `json:"path" doc:"Path of the listed folder. Empty at the top level." example:"chat/2026-12"`
	Files  []File     `json:"files" nullable:"false" doc:"Folders first, then files, each by name"`
}

type fileOutput struct {
	Body File
}

type listingOutput struct {
	Body Listing
}

type listFilesInput struct {
	Project uuid.UUID `path:"project"`
	Path    string    `query:"path" doc:"Path of a folder. Without it, the top level is listed." example:"chat/2026-12"`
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

type moveFileInput struct {
	Project uuid.UUID `path:"project"`
	File    uuid.UUID `path:"file"`
	Body    struct {
		Parent *uuid.UUID `json:"parent" doc:"Folder that receives the file. Null moves it to the top level."`
	}
}

type fileID struct {
	Project uuid.UUID `path:"project"`
	File    uuid.UUID `path:"file"`
}

func (c *Core) registerFiles(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-files",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/files",
		Summary:     "List the files and folders in one folder of the project files",
	}, c.listFiles)

	huma.Register(api, huma.Operation{
		OperationID: "create-folder",
		Method:      http.MethodPost,
		Path:        "/api/projects/{project}/folders",
		Summary:     "Create an empty folder in the project files. An existing folder with this name is returned.",
	}, c.createFolder)

	huma.Register(api, huma.Operation{
		OperationID:   "rename-file",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/files/{file}/name",
		Summary:       "Rename a file or a folder",
		DefaultStatus: http.StatusNoContent,
	}, c.renameFile)

	huma.Register(api, huma.Operation{
		OperationID:   "move-file",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/files/{file}/parent",
		Summary:       "Move a file or a folder to another folder",
		DefaultStatus: http.StatusNoContent,
	}, c.moveFile)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-file",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}/files/{file}",
		Summary:       "Delete a file, or a folder with its contents",
		DefaultStatus: http.StatusNoContent,
	}, c.deleteFile)
}

func (c *Core) listFiles(ctx context.Context, in *listFilesInput) (*listingOutput, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	listing := Listing{Path: strings.Join(names(in.Path), "/")}

	folder, err := c.fileAt(ctx, in.Project, in.Path)
	if errors.Is(err, errNoFile) || folder != nil && !folder.Folder {
		return nil, errNoFolder
	}
	if err != nil {
		return nil, err
	}
	if folder != nil {
		listing.Folder = &folder.ID
	}

	files, err := c.queries.Children(ctx, db.ChildrenParams{ProjectID: in.Project, ParentID: listing.Folder})
	listing.Files = presentFiles(files)

	return &listingOutput{Body: listing}, err
}

func (c *Core) createFolder(ctx context.Context, in *folderInput) (*fileOutput, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	var made db.File

	err := c.change(ctx, in.Project, func(queries *db.Queries) error {
		wanted := db.SaveFileParams{ProjectID: in.Project, ParentID: in.Body.Parent, Author: "owner"}

		parent, err := folderFor(ctx, queries, wanted, nil)
		if err != nil {
			return err
		}

		made, err = folder(ctx, queries, wanted, parent, in.Body.Name)
		return err
	})

	return &fileOutput{Body: presentFile(made)}, err
}

func (c *Core) renameFile(ctx context.Context, in *renameFileInput) (*struct{}, error) {
	return nil, c.move(ctx, in.Project, in.File, func(place *db.MoveFileParams) { place.Name = in.Body.Name })
}

func (c *Core) moveFile(ctx context.Context, in *moveFileInput) (*struct{}, error) {
	return nil, c.move(ctx, in.Project, in.File, func(place *db.MoveFileParams) { place.ParentID = in.Body.Parent })
}

func (c *Core) deleteFile(ctx context.Context, in *fileID) (*struct{}, error) {
	var removed []uuid.UUID

	err := c.change(ctx, in.Project, func(queries *db.Queries) (err error) {
		removed, err = queries.DeleteFile(ctx, db.DeleteFileParams{ProjectID: in.Project, ID: in.File})
		return err
	})
	if err != nil {
		return nil, err
	}

	for _, file := range removed {
		os.Remove(c.filePath(in.Project, file))
	}

	return nil, nil
}

func (c *Core) upload(w http.ResponseWriter, r *http.Request) {
	project, id, err := fileIDs(r)
	if err != nil {
		http.Error(w, "This address is not valid.", http.StatusNotFound)
		return
	}

	query := r.URL.Query()
	file := db.SaveFileParams{
		ID:        id,
		ProjectID: project,
		ParentID:  optionalID(query.Get("parent")),
		Name:      cmp.Or(strings.TrimSpace(query.Get("name")), "file"),
		MediaType: cmp.Or(r.Header.Get("Content-Type"), mime.TypeByExtension(filepath.Ext(query.Get("name")))),
		Author:    "owner",
		MessageID: optionalID(query.Get("message")),
		ThreadID:  optionalID(query.Get("thread")),
	}

	var folders []string
	if file.MessageID != nil {
		file.ParentID, folders = nil, chatFolder(time.Now().In(c.zone(r.Context())))
	}

	_, err = c.write(r.Context(), file, folders, http.MaxBytesReader(w, r.Body, maxFile))

	var refused huma.StatusError
	if errors.As(err, &refused) && refused.GetStatus() < http.StatusInternalServerError {
		http.Error(w, refused.Error(), refused.GetStatus())
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "file was not saved", "project", project, "error", err)
		http.Error(w, "The server could not save the file.", http.StatusInternalServerError)
		return
	}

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

func (c *Core) deliverFromEnvironment(ctx context.Context, r *run, inside string) (string, error) {
	if !filepath.IsAbs(inside) {
		inside = filepath.Join(workFolder, inside)
	}

	archive, err := c.box.Take(ctx, environmentName(r.thread.ID), inside)
	if err != nil {
		return "", fmt.Errorf("the file %s was not found in the environment", inside)
	}
	defer archive.Close()

	return c.deliverArchive(ctx, r, filepath.Base(inside), archive)
}

func (c *Core) deliverArchive(ctx context.Context, r *run, name string, archive io.Reader) (string, error) {
	content := tar.NewReader(archive)

	entry, err := content.Next()
	if err != nil || entry.Typeflag != tar.TypeReg {
		return "", errors.New("give the path of one file, not of a folder")
	}
	if entry.Size > maxFile {
		return "", errors.New("one file can be 100 MB at most")
	}

	file, err := c.write(ctx, db.SaveFileParams{
		ID:        uuid.New(),
		ProjectID: r.project.ID,
		Name:      name,
		MediaType: mime.TypeByExtension(filepath.Ext(name)),
		Author:    "thread",
		StepID:    &r.step.ID,
		ThreadID:  &r.thread.ID,
	}, threadFolder(*r.thread), content)
	if err != nil {
		return "", err
	}

	place, err := c.pathOf(ctx, r.project.ID, file.ID)
	if err != nil {
		return "", err
	}

	link := fmt.Sprintf("[%s](/api/projects/%s/files/%s/content)", file.Name, r.project.ID, file.ID)
	if strings.HasPrefix(file.MediaType, "image/") {
		link = "!" + link
	}

	return fmt.Sprintf("The file is delivered. The owner sees it in this thread and in Context, Files. Its path is %s. Its id is %s. To show it in a message, write this Markdown: %s", place, file.ID, link), nil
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
		Text:      row.Text != nil && *row.Text,
		Author:    row.Author,
		Step:      row.StepID,
		Message:   row.MessageID,
		Thread:    row.ThreadID,
		At:        row.CreatedAt,
	}
}
