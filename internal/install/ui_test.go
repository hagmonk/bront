package install

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPreferencesDraft(t *testing.T) {
	var calls int
	p := newPreferences(defaults(), func(s Settings) error {
		calls++
		if s.Search || s.Order != "newest" || s.SearchKey != "ctrl+b>/" {
			t.Fatalf("unexpected save %#v", s)
		}
		if calls == 1 {
			return errors.New("duplicate key\x1b[5m")
		}
		return nil
	})
	p.Update(tea.WindowSizeMsg{Width: 96, Height: 24})
	p.View()
	click := func(label string) {
		t.Helper()
		for y, i := range p.rows {
			if p.items[i].name == label {
				p.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 4, Y: y})
				return
			}
		}
		t.Fatalf("missing %q", label)
	}
	click("Search all panes")
	click("First occurrence")
	click("Search")
	p.Update(tea.PasteMsg{Content: "ctrl+b>/x"})
	p.key("backspace", "")
	p.key("enter", "")
	if calls != 0 || p.initial != defaults() || p.draft.Order != "newest" {
		t.Fatal("draft changed saved state")
	}
	p.View()
	_, cmd := p.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 5, Y: 23})
	if cmd == nil || !p.saving || p.key("ctrl+s", "") != nil {
		t.Fatal("save should be single flight")
	}
	p.Update(cmd())
	if text := p.View().Content; !strings.Contains(text, "duplicate key") || strings.Contains(text, "\x1b[5m") {
		t.Fatal("error message missing or unsafe")
	}
	p.key("enter", "")
	_, quit := p.Update(p.key("ctrl+s", "")())
	if calls != 2 || quit == nil {
		t.Fatal("expected successful retry")
	}
}

func TestPreferencesConfirmPermissions(t *testing.T) {
	p := newPreferences(defaults(), nil)
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for i, r := range p.items {
		if r.toggle == &p.draft.Yolo {
			p.pos = i
		}
	}
	for _, key := range []string{"enter", "esc", "n"} {
		p.key("enter", "")
		if !strings.Contains(p.View().Content, "sandbox") || p.draft.Yolo || p.key("ctrl+s", "") != nil {
			t.Fatal("must confirm before enabling")
		}
		p.key(key, "")
		if p.draft.Yolo || p.confirm {
			t.Fatal("cancel failed")
		}
	}
	p.key("right", "")
	p.key("y", "y")
	if !p.draft.Yolo || p.confirm {
		t.Fatal("expected confirmed toggle")
	}
	p.key("enter", "")
	if p.draft.Yolo {
		t.Fatal("could not disable")
	}
	p.key("end", "")
	p.key("enter", "")
	p.Update(tea.PasteMsg{Content: "cmd+x"})
	p.key("esc", "")
	if p.draft.ReorderKey != "" || p.editing {
		t.Fatal("edit not cancelled")
	}
	p.key("home", "")
	p.key("enter", "")
	if p.key("esc", "") == nil {
		t.Fatal("expected cancel without save")
	}
}

func TestPreferencesSize(t *testing.T) {
	p := newPreferences(defaults(), nil)
	for _, size := range [][2]int{{1, 1}, {32, 7}, {45, 11}, {80, 24}, {120, 17}, {92, 24}} {
		p.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for range p.items {
			view := p.View()
			if !view.AltScreen || view.MouseMode != tea.MouseModeCellMotion {
				t.Fatal("mouse disabled")
			}
			lines := strings.Split(view.Content, "\n")
			if len(lines) != size[1] || size[1] > 2 && !strings.Contains(view.Content, "▌") {
				t.Fatalf("incorrect height or selection at %v", size)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > size[0] {
					t.Fatalf("overflow at %v: %q", size, line)
				}
			}
			p.key("down", "")
		}
		p.key("home", "")
	}
}

func TestPreferencesInterruptedSave(t *testing.T) {
	release := make(chan struct{})
	finished := false
	p := newPreferences(defaults(), func(Settings) error {
		<-release
		finished = true
		return nil
	})
	p.key("enter", "")
	p.key("ctrl+s", "") // simulate shutdown before Bubble Tea dispatches this command
	close(release)
	p.pending.Wait()
	if !finished {
		t.Fatal("lost in-flight write")
	}
}

func TestReorderPauseAndResume(t *testing.T) {
	s := defaults()
	if err := s.apply([]string{"reorder=true", "reorder_paused=true"}); err != nil {
		t.Fatal(err)
	}
	p := newPreferences(s, nil)
	p.Update(tea.WindowSizeMsg{Width: 96, Height: 24})
	for i, r := range p.items {
		if r.toggle == &p.draft.Reorder {
			p.pos = i
		}
	}
	if !strings.Contains(p.View().Content, "Paused") {
		t.Fatal("pause invisible")
	}
	p.key("enter", "")
	if !p.draft.Reorder || p.draft.ReorderPaused {
		t.Fatal("resume failed")
	}
	p.key("enter", "")
	if p.draft.Reorder || p.draft.ReorderPaused {
		t.Fatal("disable failed")
	}
	if err := s.apply([]string{"reorder=false"}); err != nil || s.ReorderPaused {
		t.Fatal(s, err)
	}
	if err := s.apply([]string{"reorder_paused=true"}); err == nil {
		t.Fatal("pause requires enabled feature")
	}
}
