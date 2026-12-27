package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/azrila-com/zehin-ai/server/db/dbtest"
)

func TestFilePathsMigrationKeepsExistingFiles(t *testing.T) {
	ctx := context.Background()

	shop, blog, thread, message := numbered(901), numbered(902), numbered(903), numbered(904)
	pool := before(t, "file_paths", shop, blog)

	_, err := pool.Exec(ctx, `insert into threads (id, project_id, name, assignment) values ($1, $2, 'Export error', 'Find the cause.')`, thread, shop)
	if err != nil {
		t.Fatal(err)
	}

	files := []struct {
		id      int
		project uuid.UUID
		parent  int
		folder  bool
		name    string
		day     int
		message bool
		thread  bool
		renamed string
		author  string
	}{
		{id: 1, project: shop, name: "report (2).pdf", day: 1, renamed: "report (2).pdf", author: "owner"},
		{id: 2, project: shop, name: "report.pdf", day: 2, renamed: "report.pdf", author: "owner"},
		{id: 3, project: shop, name: "report.pdf", day: 3, thread: true, renamed: "report (3).pdf", author: "thread"},
		{id: 4, project: shop, name: "report.pdf", day: 4, message: true, renamed: "report (4).pdf", author: "owner"},
		{id: 5, project: blog, name: "report.pdf", day: 5, renamed: "report.pdf", author: "owner"},

		{id: 10, project: shop, folder: true, name: "docs", day: 1, renamed: "docs", author: "owner"},
		{id: 11, project: shop, folder: true, name: "docs", day: 2, renamed: "docs (2)", author: "owner"},
		{id: 12, project: shop, parent: 10, name: "notes", day: 1, renamed: "notes", author: "owner"},
		{id: 13, project: shop, parent: 10, name: "notes", day: 2, renamed: "notes (2)", author: "owner"},
		{id: 14, project: shop, parent: 11, name: "notes", day: 3, renamed: "notes", author: "owner"},

		{id: 20, project: shop, name: ".env", day: 1, renamed: ".env", author: "owner"},
		{id: 21, project: shop, name: ".env", day: 2, renamed: ".env (2)", author: "owner"},
		{id: 22, project: shop, name: "archive.tar.gz", day: 1, renamed: "archive.tar.gz", author: "owner"},
		{id: 23, project: shop, name: "archive.tar.gz", day: 2, renamed: "archive.tar (2).gz", author: "owner"},
		{id: 24, project: shop, name: "data", day: 1, renamed: "data", author: "owner"},
		{id: 25, project: shop, folder: true, name: "data", day: 2, renamed: "data (2)", author: "owner"},
		{id: 26, project: shop, folder: true, name: "v1.2", day: 1, renamed: "v1.2", author: "owner"},
		{id: 27, project: shop, folder: true, name: "v1.2", day: 2, thread: true, renamed: "v1.2 (2)", author: "owner"},

		{id: 31, project: shop, name: "same.txt", day: 6, renamed: "same (2).txt", author: "owner"},
		{id: 30, project: shop, name: "same.txt", day: 6, renamed: "same.txt", author: "owner"},
		{id: 32, project: shop, name: "screen.png", day: 7, message: true, thread: true, renamed: "screen.png", author: "owner"},

		{id: 50, project: shop, name: strings.Repeat("a", 200), day: 1, renamed: strings.Repeat("a", 200), author: "owner"},
		{id: 51, project: shop, name: strings.Repeat("a", 200), day: 2, renamed: strings.Repeat("a", 196) + " (2)", author: "owner"},
		{id: 52, project: shop, name: strings.Repeat("a", 196) + ".pdf", day: 1, renamed: strings.Repeat("a", 196) + ".pdf", author: "owner"},
		{id: 53, project: shop, name: strings.Repeat("a", 196) + ".pdf", day: 2, renamed: strings.Repeat("a", 192) + " (2).pdf", author: "owner"},
		{id: 54, project: shop, name: strings.Repeat("ə", 125) + ".pdf", day: 1, renamed: strings.Repeat("ə", 125) + ".pdf", author: "owner"},
		{id: 55, project: shop, name: strings.Repeat("ə", 125) + ".pdf", day: 2, renamed: strings.Repeat("ə", 123) + " (2).pdf", author: "owner"},
	}

	for _, file := range files {
		var parent, sent, delivered *uuid.UUID
		if file.parent != 0 {
			parent = new(numbered(file.parent))
		}
		if file.message {
			sent = &message
		}
		if file.thread {
			delivered = &thread
		}

		_, err := pool.Exec(ctx, `
			insert into files (id, project_id, parent_id, folder, name, message_id, thread_id, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8)`,
			numbered(file.id), file.project, parent, file.folder, file.name, sent, delivered, day(file.day))
		if err != nil {
			t.Fatal(err)
		}
	}

	if err := migrate(ctx, pool, math.MaxInt64); err != nil {
		t.Fatal(err)
	}

	queries := New(pool)

	for _, file := range files {
		saved, err := queries.File(ctx, FileParams{ProjectID: file.project, ID: numbered(file.id)})
		if err != nil {
			t.Fatalf("file %d: %v", file.id, err)
		}

		if saved.Name != file.renamed {
			t.Errorf("file %d: name is %q, want %q", file.id, saved.Name, file.renamed)
		}
		if saved.Author != file.author {
			t.Errorf("file %d: author is %q, want %q", file.id, saved.Author, file.author)
		}
		if saved.StepID != nil || saved.Text != nil {
			t.Errorf("file %d: step is %v and text is %v, want both empty", file.id, saved.StepID, saved.Text)
		}
		if !saved.CreatedAt.Equal(day(file.day)) {
			t.Errorf("file %d: time is %v, want %v", file.id, saved.CreatedAt, day(file.day))
		}
		if file.parent == 0 && saved.ParentID != nil || file.parent != 0 && (saved.ParentID == nil || *saved.ParentID != numbered(file.parent)) {
			t.Errorf("file %d: folder is %v, want %d", file.id, saved.ParentID, file.parent)
		}
	}

	twice := SaveFileParams{ID: numbered(40), ProjectID: shop, Name: "report.pdf", Author: "owner"}
	if _, err := queries.SaveFile(ctx, twice); !duplicate(err) {
		t.Errorf("a second report.pdf at the top level: %v, want a refusal", err)
	}

	twice.ParentID = new(numbered(10))
	twice.Name = "notes"
	if _, err := queries.SaveFile(ctx, twice); !duplicate(err) {
		t.Errorf("a second notes in docs: %v, want a refusal", err)
	}

	twice.Name = "report.pdf"
	if _, err := queries.SaveFile(ctx, twice); err != nil {
		t.Errorf("report.pdf in docs: %v", err)
	}
}

func TestFilePathsMigrationNumbersManyFilesWithOneName(t *testing.T) {
	shop := numbered(901)
	pool := before(t, "file_paths", shop)

	const pasted = 3000

	_, err := pool.Exec(context.Background(), `
		insert into files (id, project_id, name, created_at)
		select gen_random_uuid(), $1::uuid, 'image.png', $2::timestamptz + nth * interval '1 minute' from generate_series(1, $3::integer) nth
		union all
		select gen_random_uuid(), $1, 'image (3).png', $2`, shop, day(1), pasted)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := migrate(ctx, pool, versionOf(t, "file_paths")); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, `select name from files where project_id = $1 order by created_at`, shop)
	if err != nil {
		t.Fatal(err)
	}

	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"image (3).png", "image.png", "image (2).png", "image (4).png", "image (5).png"}
	if len(names) != pasted+1 || !slices.Equal(names[:5], want) || names[pasted] != fmt.Sprintf("image (%d).png", pasted+1) {
		t.Errorf("%d names, the first are %q, the last is %q", len(names), names[:min(len(names), 5)], names[len(names)-1])
	}
}

func before(t *testing.T, migration string, projects ...uuid.UUID) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dbtest.Create(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := migrate(ctx, pool, versionOf(t, migration)-1); err != nil {
		t.Fatal(err)
	}

	for _, project := range projects {
		_, err := pool.Exec(ctx, `
			insert into projects (id, name, coordinator_provider, coordinator_model, coordinator_effort)
			values ($1, 'Test', 'claude', 'claude-sonnet-5-6', 'medium')`, project)
		if err != nil {
			t.Fatal(err)
		}
	}

	return pool
}

func versionOf(t *testing.T, migration string) int64 {
	t.Helper()

	found, err := fs.Glob(embedded, "migrations/*_"+migration+".sql")
	if err != nil || len(found) != 1 {
		t.Fatalf("the migration %s is in %q, %v", migration, found, err)
	}

	number, _, _ := strings.Cut(path.Base(found[0]), "_")

	version, err := strconv.ParseInt(number, 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	return version
}

func numbered(number int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", number))
}

func day(number int) time.Time {
	return time.Date(2026, time.January, number, 9, 0, 0, 0, time.UTC)
}

func duplicate(err error) bool {
	var refused *pgconn.PgError

	return errors.As(err, &refused) && refused.Code == "23505" && refused.ConstraintName == "one_name_in_folder"
}
