// Package install manages Bront's explicitly delimited portion of Rex configuration.
package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type Settings struct {
	Search        bool   `json:"search"`
	Launch        bool   `json:"launch"`
	Navigation    bool   `json:"navigation"`
	Cleanup       bool   `json:"cleanup"`
	Inspect       bool   `json:"inspect"`
	Reorder       bool   `json:"reorder"`
	ReorderPaused bool   `json:"reorder_paused,omitempty"`
	Audit         bool   `json:"audit"`
	Yolo          bool   `json:"yolo"`
	Sort          string `json:"sort"`
	Order         string `json:"order"`
	SearchKey     string `json:"search_key"`
	SplitKey      string `json:"split_key"`
	TabKey        string `json:"tab_key"`
	BackKey       string `json:"back_key"`
	ForwardKey    string `json:"forward_key"`
	ReorderKey    string `json:"reorder_key"`
}

func defaults() Settings {
	return Settings{Search: true, Launch: true, Navigation: true, Cleanup: true, Inspect: true, Sort: "relevance", Order: "best"}
}

func (s Settings) validate() error {
	if s.ReorderPaused && !s.Reorder {
		return errors.New("pausing tab sorting requires reorder=true")
	}
	switch s.Sort {
	case "recent", "oldest":
		if !s.Reorder {
			return errors.New("input sorting requires Reorder")
		}
	case "relevance", "lines":
	default:
		return errors.New("sort must be relevance, lines, recent or oldest")
	}
	switch s.Order {
	case "best", "newest", "oldest":
	default:
		return errors.New("order must be best, newest or oldest")
	}
	for _, key := range []string{s.SearchKey, s.SplitKey, s.TabKey, s.BackKey, s.ForwardKey, s.ReorderKey} {
		if strings.ContainsAny(key, "\n\r\x00") {
			return errors.New("invalid shortcut")
		}
	}
	return nil
}

func (s *Settings) apply(args []string) error {
	// The JSON keys are also the CLI names. Only exact booleans enable features.
	data, _ := json.Marshal(s)
	var values map[string]any
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	// Older managed stanzas omit this field. Setting reorder on its own
	// always leaves the feature in the requested state, clearing a pause.
	values["reorder_paused"] = s.ReorderPaused
	explicitPause := false
	for _, arg := range args {
		k, v, ok := strings.Cut(arg, "=")
		if !ok {
			return fmt.Errorf("expected name=value, got %q", arg)
		}
		switch values[k].(type) {
		case bool:
			if v != "true" && v != "false" {
				return fmt.Errorf("%s requires true or false", k)
			}
			values[k] = v == "true"
			if k == "reorder_paused" {
				explicitPause = true
			}
			if k == "reorder" && !explicitPause {
				values["reorder_paused"] = false
			}
		case string:
			values[k] = v
		default:
			return fmt.Errorf("unknown setting %q", k)
		}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, s); err != nil {
		return err
	}
	return s.validate()
}
