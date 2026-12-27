package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func repo(t *testing.T) string {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "config", "user.name", "test")
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "core.autocrlf", "false")
	return dir
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := run(context.Background(), dir, nil, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(out)
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "missing"
	}
	return string(data)
}

func snapshot(t *testing.T, dir string) string {
	t.Helper()
	tree, err := Git{}.Snapshot(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestRepo(t *testing.T) {
	if (Git{}).Repo(context.Background(), t.TempDir()) || !(Git{}).Repo(context.Background(), repo(t)) {
		t.Error("only a folder with git is a repository")
	}
}

func TestSnapshotLeavesTheIndexAlone(t *testing.T) {
	dir := repo(t)
	write(t, dir, "staged.txt", "staged")
	git(t, dir, "add", "staged.txt")
	write(t, dir, "new.txt", "new")
	before := git(t, dir, "status", "--short")

	changed, err := Git{}.Changed(context.Background(), dir, "", snapshot(t, dir))

	if err != nil || !slices.Equal(changed, []string{"new.txt", "staged.txt"}) {
		t.Errorf("changed = %v, %v; want both files in a repository with no commits", changed, err)
	}
	if after := git(t, dir, "status", "--short"); after != before {
		t.Errorf("status = %q, want it untouched: %q", after, before)
	}
}

func TestCommitTakesOnlyTheGivenFiles(t *testing.T) {
	dir := repo(t)
	for _, name := range []string{"old.txt", "gone.txt", "mine.txt"} {
		write(t, dir, name, "1")
	}
	git(t, dir, "add", "--all")
	git(t, dir, "commit", "-qm", "first")
	write(t, dir, "mine.txt", "my work")
	git(t, dir, "add", "mine.txt")
	write(t, dir, "old.txt", "2")
	write(t, dir, "pages/[id] año.tsx", "page")
	os.Remove(filepath.Join(dir, "gone.txt"))

	err := Git{}.Commit(context.Background(), dir, "ai work", []string{"old.txt", "gone.txt", "pages/[id] año.tsx"})

	if err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "-c", "core.quotepath=off", "show", "--name-status", "--format=%s"); got != "ai work\n\nD\tgone.txt\nM\told.txt\nA\tpages/[id] año.tsx" {
		t.Errorf("commit = %q", got)
	}
	if got := git(t, dir, "status", "--short"); got != "M  mine.txt" {
		t.Errorf("status = %q, want the user's file still staged", got)
	}
}

func TestRestoreBringsFilesBack(t *testing.T) {
	dir := repo(t)
	write(t, dir, "sub/edited.txt", "before")
	write(t, dir, "sub/deleted.txt", "before")
	write(t, dir, "outside.txt", "before")
	sub := filepath.Join(dir, "sub")
	start := snapshot(t, sub)
	write(t, dir, "sub/edited.txt", "after")
	write(t, dir, "sub/deep/new.txt", "after")
	os.Remove(filepath.Join(sub, "deleted.txt"))
	files, err := Git{}.Changed(context.Background(), sub, start, snapshot(t, sub))
	if err != nil || !slices.Equal(files, []string{"deep/new.txt", "deleted.txt", "edited.txt"}) {
		t.Fatalf("changed = %v, %v; want paths from the project folder", files, err)
	}
	write(t, dir, "sub/mine.txt", "written later")

	if err := (Git{}).Restore(context.Background(), sub, start, files); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{"edited.txt": "before", "deleted.txt": "before", "deep/new.txt": "missing", "mine.txt": "written later"} {
		if got := read(sub, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
