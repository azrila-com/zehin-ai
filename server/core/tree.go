package core

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"uuid"

	"github.com/azrila-com/zehin-ai/server/db"
)

type shown struct {
	path   string
	folder bool
	source string
}

type locks struct {
	mu     sync.Mutex
	locked map[uuid.UUID]*sync.Mutex
}

func (l *locks) of(id uuid.UUID) *sync.Mutex {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.locked == nil {
		l.locked = map[uuid.UUID]*sync.Mutex{}
	}
	if l.locked[id] == nil {
		l.locked[id] = &sync.Mutex{}
	}

	return l.locked[id]
}

func arrange(files []db.File, stored func(file uuid.UUID) string) []shown {
	rows := slices.Clone(files)
	slices.SortFunc(rows, func(a, b db.File) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), a.ID.Compare(b.ID))
	})

	known := make(map[uuid.UUID]db.File, len(rows))
	for _, row := range rows {
		known[row.ID] = row
	}

	var wanted []shown
	folders := map[string]bool{}
	places := map[uuid.UUID]string{}

	place := func(row db.File) string { return "" }
	place = func(row db.File) string {
		if at, placed := places[row.ID]; placed {
			return at
		}
		places[row.ID] = ""

		at := filepath.Base(row.Name)
		if at == "." || at == ".." || at == string(filepath.Separator) {
			return ""
		}

		if row.ParentID != nil {
			parent := known[*row.ParentID]
			inside := place(parent)

			if !parent.Folder || inside == "" {
				return ""
			}

			at = filepath.Join(inside, at)
		}

		folder, taken := folders[at]
		if taken && !(folder && row.Folder) {
			return ""
		}
		if !taken {
			folders[at] = row.Folder
			wanted = append(wanted, shown{path: at, folder: row.Folder, source: stored(row.ID)})
		}

		places[row.ID] = at
		return at
	}

	for _, folder := range []bool{true, false} {
		for _, row := range rows {
			if row.Folder == folder {
				place(row)
			}
		}
	}

	return wanted
}

func mirror(tree string, wanted []shown) error {
	expected := make(map[string]shown, len(wanted))
	for _, entry := range wanted {
		expected[entry.path] = entry
	}

	var problems []error

	filepath.WalkDir(tree, func(path string, found fs.DirEntry, err error) error {
		if err != nil {
			problems = append(problems, err)
			return nil
		}
		if path == tree {
			return nil
		}

		inside, _ := filepath.Rel(tree, path)

		entry, belongs := expected[inside]
		if belongs && entry.folder == found.IsDir() && (entry.folder || linked(found, entry.source)) {
			return nil
		}

		if err := os.RemoveAll(path); err != nil {
			problems = append(problems, err)
		}
		if found.IsDir() {
			return fs.SkipDir
		}

		return nil
	})

	for _, entry := range wanted {
		target := filepath.Join(tree, entry.path)

		if entry.folder {
			os.Mkdir(target, 0o755)
			continue
		}

		err := os.Link(entry.source, target)
		if err != nil && !errors.Is(err, fs.ErrExist) && !errors.Is(err, syscall.ENAMETOOLONG) {
			problems = append(problems, err)
		}
	}

	return errors.Join(problems...)
}

func linked(found fs.DirEntry, source string) bool {
	have, err := found.Info()
	if err != nil {
		return false
	}

	want, err := os.Stat(source)
	return err == nil && os.SameFile(have, want)
}
