package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedRoundTrip(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Rex ]=] 茶")
	b := stanza{Binary: filepath.Join(root, "bront"), Config: filepath.Join(root, "init.lua"), Settings: defaults()}
	b.Settings.ForwardKey = "cmd+]"
	b.Settings.SearchKey = "ctrl+b>/"
	const pre = "-- local preferences\r\n"
	const post = "\n-- another plugin\n"
	line := b.render()
	before, after, got, err := parse(pre + line + post)
	if err != nil || got != b || before != pre || after != post {
		t.Fatal(err, before, after, got)
	}
	for _, wrong := range []string{line + "\n" + line, begin, end, line + " foo", strings.Replace(line, ".managed(", ".setup(", 1)} {
		if _, _, _, err = parse(wrong); err == nil {
			t.Fatal("accepted edited block")
		}
	}
}
func TestSettings(t *testing.T) {
	s := defaults()
	if err := s.apply([]string{"order=newest", "search_key=ctrl+b>/", "navigation=false"}); err != nil {
		t.Fatal(err)
	}
	if s.Navigation || s.Order != "newest" || s.SearchKey != "ctrl+b>/" || s.Yolo || s.Reorder || s.Audit {
		t.Fatal(s)
	}
	for _, bad := range []string{"sort=recent", "order=wrong", "unknown=true", "yolo=1", "launch", "search_key=\n", "binary=exec"} {
		copy := s
		if copy.apply([]string{bad}) == nil {
			t.Fatal(bad)
		}
	}
}
func TestNoSymlinkReplacement(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, "init.lua")
	if err := os.Symlink("other", path); err != nil {
		t.Skip(err)
	}
	if _, _, err := read(path); err == nil {
		t.Fatal("would replace a symlink")
	}
}
