package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/server/db"
)

const (
	maxFile      = 100 << 20
	maxName      = 200
	maxNameBytes = 255
	textSample   = 8000
)

type sample struct {
	start []byte
}

var extension = regexp.MustCompile(`(?s)^(.+)(\.[A-Za-z0-9]{1,10})$`)

var (
	errNoFile    = huma.Error404NotFound("This file does not exist.")
	errNoFolder  = huma.Error404NotFound("This folder does not exist.")
	errBadName   = huma.Error422UnprocessableEntity("A name has 1 to 200 characters, at most 255 bytes and no slash.")
	errNameTaken = huma.Error409Conflict("A file or a folder with this name already exists here.")
	errInside    = huma.Error409Conflict("A folder cannot move into itself or into a folder inside it.")
	errTooLarge  = huma.Error413RequestEntityTooLarge("This file is too large. One file can be 100 MB at most.")
)

func (c *Core) write(ctx context.Context, file db.SaveFileParams, folders []string, content io.Reader) (db.File, error) {
	name, err := cleanName(file.Name)
	if err != nil {
		return db.File{}, err
	}
	file.Name = name

	if saved, err := c.queries.File(ctx, db.FileParams{ProjectID: file.ProjectID, ID: file.ID}); !errors.Is(err, pgx.ErrNoRows) {
		return saved, err
	}

	received := uuid.New()
	defer os.Remove(c.filePath(file.ProjectID, received))

	start := &sample{}
	file.Size, err = c.store(file.ProjectID, received, io.TeeReader(io.LimitReader(content, maxFile+1), start))

	var refused *http.MaxBytesError
	if file.Size > maxFile || errors.As(err, &refused) {
		err = errTooLarge
	}
	if err != nil {
		return db.File{}, err
	}

	text := start.text()
	file.Text = &text

	var saved db.File

	err = c.change(ctx, file.ProjectID, func(queries *db.Queries) error {
		parent, err := folderFor(ctx, queries, file, folders)
		if err != nil {
			return err
		}
		file.ParentID = parent

		file.Name, err = freeName(ctx, queries, file)
		if err != nil {
			return err
		}

		saved, err = queries.SaveFile(ctx, file)
		if errors.Is(err, pgx.ErrNoRows) {
			saved, err = queries.File(ctx, db.FileParams{ProjectID: file.ProjectID, ID: file.ID})
			return err
		}
		if err != nil {
			return err
		}

		return os.Rename(c.filePath(file.ProjectID, received), c.filePath(file.ProjectID, file.ID))
	})

	return saved, err
}

func (c *Core) move(ctx context.Context, project, id uuid.UUID, to func(place *db.MoveFileParams)) error {
	return c.change(ctx, project, func(queries *db.Queries) error {
		file, err := queries.File(ctx, db.FileParams{ProjectID: project, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoFile
		}
		if err != nil {
			return err
		}

		place := db.MoveFileParams{ProjectID: project, ID: id, ParentID: file.ParentID, Name: file.Name}
		to(&place)

		if place.Name != file.Name {
			if place.Name, err = cleanName(place.Name); err != nil {
				return err
			}
		}

		if place.ParentID != nil {
			trail, err := queries.FileTrail(ctx, db.FileTrailParams{ProjectID: project, ID: *place.ParentID})
			if err != nil {
				return err
			}
			if len(trail) == 0 || !trail[len(trail)-1].Folder {
				return errNoFolder
			}
			if slices.ContainsFunc(trail, func(above db.File) bool { return above.ID == id }) {
				return errInside
			}
		}

		taken, err := queries.Child(ctx, db.ChildParams{ProjectID: project, ParentID: place.ParentID, Name: place.Name})
		if err == nil && taken.ID != id {
			return errNameTaken
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		return queries.MoveFile(ctx, place)
	})
}

func (c *Core) change(ctx context.Context, project uuid.UUID, apply func(queries *db.Queries) error) error {
	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		queries := c.queries.WithTx(tx)

		if err := queries.LockFiles(ctx, project); err != nil {
			return err
		}

		return apply(queries)
	})
	if err != nil {
		return err
	}

	c.refreshFiles(ctx, project)
	c.changedFiles(project)
	return nil
}

func (c *Core) changedFiles(project uuid.UUID) {
	c.events.Changed(path(project, "/context"))
	c.events.Changed(path(project, "/files"))
}

func (c *Core) fileAt(ctx context.Context, project uuid.UUID, location string) (*db.File, error) {
	var file *db.File

	for _, name := range names(location) {
		above := (*uuid.UUID)(nil)
		if file != nil {
			above = &file.ID
		}

		child, err := c.queries.Child(ctx, db.ChildParams{ProjectID: project, ParentID: above, Name: name})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errNoFile
		}
		if err != nil {
			return nil, err
		}

		file = &child
	}

	return file, nil
}

func (c *Core) pathOf(ctx context.Context, project, file uuid.UUID) (string, error) {
	trail, err := c.queries.FileTrail(ctx, db.FileTrailParams{ProjectID: project, ID: file})
	if err != nil {
		return "", err
	}
	if len(trail) == 0 {
		return "", errNoFile
	}

	parts := make([]string, len(trail))
	for i, above := range trail {
		parts[i] = above.Name
	}

	return strings.Join(parts, "/"), nil
}

func (c *Core) examineFiles(ctx context.Context) error {
	files, err := c.queries.UnexaminedFiles(ctx)
	if err != nil {
		return err
	}

	for _, file := range files {
		text, err := c.readsAsText(file.ProjectID, file.ID)
		if err != nil {
			slog.Error("file was not examined", "file", file.ID, "error", err)
			continue
		}

		if err := c.queries.SetFileText(ctx, db.SetFileTextParams{ID: file.ID, Text: &text}); err != nil {
			return err
		}
	}

	return nil
}

func (c *Core) readsAsText(project, file uuid.UUID) (bool, error) {
	stored, err := os.Open(c.filePath(project, file))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer stored.Close()

	start := &sample{}
	_, err = io.Copy(start, io.LimitReader(stored, textSample))

	return start.text(), err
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

func folderFor(ctx context.Context, queries *db.Queries, file db.SaveFileParams, folders []string) (*uuid.UUID, error) {
	parent := file.ParentID

	if parent != nil {
		found, err := queries.File(ctx, db.FileParams{ProjectID: file.ProjectID, ID: *parent})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !found.Folder {
			return nil, errNoFolder
		}
		if err != nil {
			return nil, err
		}
	}

	for _, name := range folders {
		made, err := folder(ctx, queries, file, parent, name)
		if err != nil {
			return nil, err
		}

		parent = &made.ID
	}

	return parent, nil
}

func folder(ctx context.Context, queries *db.Queries, by db.SaveFileParams, parent *uuid.UUID, name string) (db.File, error) {
	name, err := cleanName(name)
	if err != nil {
		return db.File{}, err
	}

	found, err := queries.Child(ctx, db.ChildParams{ProjectID: by.ProjectID, ParentID: parent, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return queries.SaveFile(ctx, db.SaveFileParams{
			ID:        uuid.New(),
			ProjectID: by.ProjectID,
			ParentID:  parent,
			Folder:    true,
			Name:      name,
			Author:    by.Author,
			StepID:    by.StepID,
		})
	}
	if err == nil && !found.Folder {
		err = huma.Error409Conflict(fmt.Sprintf("A file has the name %q. A folder needs this name. Rename the file first.", name))
	}

	return found, err
}

func freeName(ctx context.Context, queries *db.Queries, file db.SaveFileParams) (string, error) {
	for number := 1; ; number++ {
		name := numbered(file.Name, number)

		_, err := queries.Child(ctx, db.ChildParams{ProjectID: file.ProjectID, ParentID: file.ParentID, Name: name})
		if errors.Is(err, pgx.ErrNoRows) {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
}

func numbered(name string, number int) string {
	if number < 2 {
		return name
	}

	stem, ending := name, ""
	if parts := extension.FindStringSubmatch(name); parts != nil {
		stem, ending = parts[1], parts[2]
	}

	ending = fmt.Sprintf(" (%d)", number) + ending

	return cut(stem, maxName-utf8.RuneCountInString(ending), maxNameBytes-len(ending)) + ending
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)

	unsafe := strings.ContainsFunc(name, func(r rune) bool { return r == '/' || unicode.IsControl(r) })
	fits := utf8.RuneCountInString(name) <= maxName && len(name) <= maxNameBytes

	if name == "" || name == "." || name == ".." || unsafe || !fits || !utf8.ValidString(name) {
		return "", errBadName
	}

	return name, nil
}

func folderName(text string) string {
	name := strings.Map(func(r rune) rune {
		if r == '/' || unicode.IsControl(r) {
			return '-'
		}

		return r
	}, strings.ToValidUTF8(text, ""))

	name = strings.TrimSpace(cut(strings.TrimSpace(name), maxName, maxNameBytes))
	if name == "" || name == "." || name == ".." {
		return "thread"
	}

	return name
}

func chatFolder(now time.Time) []string {
	return []string{"chat", now.Format("2006-01")}
}

func threadFolder(thread db.Thread) []string {
	return []string{"threads", folderName(thread.Name)}
}

func names(location string) []string {
	location = strings.Trim(location, "/")
	if location == "" {
		return nil
	}

	return strings.Split(location, "/")
}

func cut(text string, characters, size int) string {
	for text != "" && (utf8.RuneCountInString(text) > characters || len(text) > size) {
		_, last := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-last]
	}

	return text
}

func (s *sample) Write(data []byte) (int, error) {
	s.start = append(s.start, data[:min(len(data), textSample-len(s.start))]...)

	return len(data), nil
}

func (s *sample) text() bool {
	start := s.start

	if len(start) == textSample {
		for range utf8.UTFMax - 1 {
			if utf8.Valid(start) {
				break
			}

			start = start[:len(start)-1]
		}
	}

	return !bytes.Contains(start, []byte{0}) && utf8.Valid(start)
}
