package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/azrila-com/zehin-ai/server/db"
)

type stock struct {
	t     *testing.T
	store string
	tree  string
	rows  []db.File
	clock time.Time
}

func newStock(t *testing.T) *stock {
	base := t.TempDir()

	s := &stock{t: t, store: filepath.Join(base, "files"), tree: filepath.Join(base, "tree"), clock: time.Unix(1_700_000_000, 0)}
	for _, folder := range []string{s.store, s.tree} {
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	return s
}

func (s *stock) add(name string, folder bool, parent *uuid.UUID) uuid.UUID {
	s.clock = s.clock.Add(time.Second)
	row := db.File{ID: uuid.New(), ParentID: parent, Folder: folder, Name: name, CreatedAt: s.clock}

	if !folder {
		if err := os.WriteFile(s.stored(row.ID), []byte("content of "+row.ID.String()), 0o644); err != nil {
			s.t.Fatal(err)
		}
	}

	s.rows = append(s.rows, row)
	return row.ID
}

func (s *stock) remove(id uuid.UUID) {
	os.Remove(s.stored(id))
	s.rows = slices.DeleteFunc(s.rows, func(row db.File) bool { return row.ID == id })
}

func (s *stock) rename(id uuid.UUID, name string) {
	for i := range s.rows {
		if s.rows[i].ID == id {
			s.rows[i].Name = name
		}
	}
}

func (s *stock) stored(id uuid.UUID) string {
	return filepath.Join(s.store, id.String())
}

func (s *stock) show() {
	s.t.Helper()

	if err := mirror(s.tree, arrange(s.rows, s.stored)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stock) expect(want map[string]uuid.UUID) {
	s.t.Helper()

	have := map[string]bool{}
	filepath.WalkDir(s.tree, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			s.t.Fatal(err)
		}
		if path != s.tree {
			inside, _ := filepath.Rel(s.tree, path)
			have[inside] = entry.IsDir()
		}

		return nil
	})

	for path, id := range want {
		folder, found := have[path]
		if !found {
			s.t.Errorf("%s is missing", path)
			continue
		}
		delete(have, path)

		if id == uuid.Nil() {
			if !folder {
				s.t.Errorf("%s is not a folder", path)
			}
			continue
		}

		content, _ := os.ReadFile(filepath.Join(s.tree, path))
		if string(content) != "content of "+id.String() {
			s.t.Errorf("%s has the content %q, not the content of %s", path, content, id)
		}
	}

	for path := range have {
		s.t.Errorf("%s must not be there", path)
	}
}

func TestMirrorChangesTheFolderInPlace(t *testing.T) {
	s := newStock(t)

	mounted, err := os.Open(s.tree)
	if err != nil {
		t.Fatal(err)
	}
	defer mounted.Close()

	before, _ := os.Stat(s.tree)

	docs := s.add("docs", true, nil)
	plan := s.add("plan.md", false, &docs)
	logo := s.add("logo.png", false, nil)
	old := s.add("old.txt", false, nil)
	drafts := s.add("drafts", true, &docs)
	draft := s.add("draft.md", false, &drafts)
	s.show()

	s.expect(map[string]uuid.UUID{
		"docs": uuid.Nil(), "docs/plan.md": plan, "docs/drafts": uuid.Nil(), "docs/drafts/draft.md": draft,
		"logo.png": logo, "old.txt": old,
	})

	kept, _ := os.Stat(filepath.Join(s.tree, "logo.png"))

	s.remove(old)
	s.remove(draft)
	s.remove(drafts)
	s.rename(plan, "roadmap.md")
	notes := s.add("notes.txt", false, nil)
	again := s.add("old.txt", true, nil)
	inside := s.add("new.txt", false, &again)
	s.show()

	s.expect(map[string]uuid.UUID{
		"docs": uuid.Nil(), "docs/roadmap.md": plan,
		"logo.png": logo, "notes.txt": notes, "old.txt": uuid.Nil(), "old.txt/new.txt": inside,
	})

	after, _ := os.Stat(s.tree)
	if !os.SameFile(before, after) {
		t.Error("the folder was replaced. A container that mounted it keeps the old, deleted folder.")
	}

	still, _ := os.Stat(filepath.Join(s.tree, "logo.png"))
	if !os.SameFile(kept, still) {
		t.Error("a file that did not change was linked again")
	}

	names, err := mounted.Readdirnames(-1)
	slices.Sort(names)
	if err != nil || strings.Join(names, " ") != "docs logo.png notes.txt old.txt" {
		t.Errorf("a handle that was open before the changes shows %q (%v)", names, err)
	}
}

func TestMirrorRepairsWhatDoesNotBelong(t *testing.T) {
	s := newStock(t)

	report := s.add("report.pdf", false, nil)
	data := s.add("data", true, nil)
	table := s.add("table.csv", false, &data)
	s.show()

	os.Remove(filepath.Join(s.tree, "report.pdf"))
	os.Mkdir(filepath.Join(s.tree, "report.pdf"), 0o755)
	os.WriteFile(filepath.Join(s.tree, "report.pdf", "stray"), nil, 0o644)
	os.RemoveAll(filepath.Join(s.tree, "data"))
	os.WriteFile(filepath.Join(s.tree, "data"), []byte("not a folder"), 0o644)
	os.Symlink(s.store, filepath.Join(s.tree, "link"))
	os.MkdirAll(filepath.Join(s.tree, "gone", "deep"), 0o755)

	other := s.add("other.bin", false, nil)
	os.Remove(filepath.Join(s.tree, "other.bin"))
	os.Link(s.stored(report), filepath.Join(s.tree, "other.bin"))
	s.show()

	s.expect(map[string]uuid.UUID{"report.pdf": report, "data": uuid.Nil(), "data/table.csv": table, "other.bin": other})

	if _, err := os.Stat(s.stored(report)); err != nil {
		t.Errorf("the link to the store was followed: %v", err)
	}
}

func TestMirrorReportsAFileWithoutContent(t *testing.T) {
	s := newStock(t)

	lost := s.add("lost.txt", false, nil)
	fine := s.add("fine.txt", false, nil)
	os.Remove(s.stored(lost))

	if err := mirror(s.tree, arrange(s.rows, s.stored)); err == nil {
		t.Error("a file without content gave no error")
	}

	s.expect(map[string]uuid.UUID{"fine.txt": fine})
}

func TestMirrorLeavesOutWhatIsTooDeep(t *testing.T) {
	s := newStock(t)

	top := s.add("top.txt", false, nil)

	var parent *uuid.UUID
	for range 30 {
		parent = new(s.add(strings.Repeat("d", 200), true, parent))
	}
	s.add("deep.txt", false, parent)

	s.show()
	s.show()

	files := 0
	filepath.WalkDir(s.tree, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if !entry.IsDir() {
			files++
		}

		return nil
	})

	content, _ := os.ReadFile(filepath.Join(s.tree, "top.txt"))
	if files != 1 || string(content) != "content of "+top.String() {
		t.Errorf("the folder holds %d files and top.txt has the content %q", files, content)
	}
	if _, err := os.Stat(filepath.Join(s.tree, strings.Repeat("d", 200))); err != nil {
		t.Errorf("the first folder of the chain is missing: %v", err)
	}
}

func TestArrangeKeepsEveryPathInsideTheFolder(t *testing.T) {
	s := newStock(t)

	docs := s.add("docs", true, nil)
	first := s.add("same.txt", false, &docs)
	s.add("same.txt", false, &docs)
	twin := s.add("docs", true, nil)
	merged := s.add("merged.txt", false, &twin)
	s.add("docs", false, nil)
	nested := s.add("a/b/nested.txt", false, nil)

	up := s.add("..", true, nil)
	s.add("escaped.txt", false, &up)
	s.add(".", false, nil)
	s.add("", false, nil)
	s.add("/", false, nil)
	s.add(strings.Repeat("n", 256), false, nil)
	s.add("child.txt", false, &first)

	loop, other := uuid.New(), uuid.New()
	s.rows = append(s.rows,
		db.File{ID: loop, ParentID: &other, Folder: true, Name: "loop", CreatedAt: s.clock},
		db.File{ID: other, ParentID: &loop, Folder: true, Name: "other", CreatedAt: s.clock},
		db.File{ID: uuid.New(), ParentID: new(uuid.New()), Name: "orphan.txt", CreatedAt: s.clock},
	)

	slices.Reverse(s.rows)
	s.show()

	s.expect(map[string]uuid.UUID{"docs": uuid.Nil(), "docs/same.txt": first, "docs/merged.txt": merged, "nested.txt": nested})

	around, _ := os.ReadDir(filepath.Dir(s.tree))
	if len(around) != 2 {
		t.Errorf("something was written beside the folder: %v", around)
	}
}
