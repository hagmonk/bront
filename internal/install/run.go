package install

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hagmonk/bront/internal/recovery/rexcli"
)

type report struct {
	Path        string
	Actions     []struct{ Name string }
	Diagnostics []struct{ Severity, Message string }
}

func (r report) has(name string) bool {
	for _, a := range r.Actions {
		if a.Name == name {
			return true
		}
	}
	return false
}

func rex(ctx context.Context, args ...string) (report, error) {
	var r report
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	args = append([]string{"--autostart=false"}, args...)
	data, err := exec.CommandContext(ctx, rexcli.Binary(ctx), append(args, "--json")...).Output()
	decode := json.Unmarshal(data, &r)
	for _, d := range r.Diagnostics {
		if d.Severity == "error" {
			return r, errors.New(d.Message)
		}
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return r, errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return r, fmt.Errorf("rex %s: %w", args[1], err)
	}
	return r, decode
}

func Run(ctx context.Context, args []string) error {
	op := args[0]
	fs := flag.NewFlagSet(op, flag.ContinueOnError)
	file := fs.String("config", "", "Rex init.lua path on this server")
	if op == "settings" {
		fs.Bool("json", true, "print JSON")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if op == "reorder-mode" {
		if fs.NArg() != 1 || (fs.Arg(0) != "pause" && fs.Arg(0) != "resume") || *file == "" {
			return errors.New("expected managed reorder mode")
		}
	} else if fs.NArg() > 0 && op != "settings" {
		return fmt.Errorf("unexpected arguments to %s", op)
	}
	if *file == "" {
		r, err := rex(ctx, "config", "check")
		if err != nil {
			return err
		}
		*file = r.Path
	}
	if !filepath.IsAbs(*file) {
		return errors.New("expected an absolute Rex configuration path")
	}
	path := filepath.Clean(*file)
	original, mode, err := read(path)
	if err != nil {
		return err
	}
	prefix, suffix, b, err := parse(original)
	if err != nil {
		return err
	}
	if b.Config != "" && b.Config != path {
		return errors.New("Bront was installed for a different Rex configuration")
	}
	if b.Binary == "" && op != "install" {
		return errors.New("run bront install first")
	}
	save := func(settings Settings) error {
		if e := settings.validate(); e != nil {
			return e
		}
		b.Settings = settings
		return replace(ctx, path, original, prefix+b.render()+suffix, mode, op)
	}
	switch op {
	case "reorder-mode":
		if !b.Settings.Reorder {
			return errors.New("Reorder is disabled. Reload Rex preferences")
		}
		b.Settings.ReorderPaused = fs.Arg(0) == "pause"
		return save(b.Settings)
	case "preferences":
		return edit(ctx, b.Settings, save)
	case "settings":
		if fs.NArg() > 0 {
			if err = b.Settings.apply(fs.Args()); err != nil {
				return err
			}
			if err = save(b.Settings); err != nil {
				return err
			}
		}
		return json.NewEncoder(os.Stdout).Encode(b.Settings)
	case "uninstall":
		if err = replace(ctx, path, original, prefix+strings.TrimPrefix(suffix, "\n"), mode, op); err != nil {
			return err
		}
		fmt.Println("Removed Bront actions. Files retained in", filepath.Dir(b.Binary))
	case "install":
		if b.Binary == "" {
			if original != "" {
				current, e := rex(ctx, "config", "check", path)
				if e != nil {
					return e
				}
				for _, a := range current.Actions {
					if strings.HasPrefix(a.Name, "bront_") {
						return errors.New("existing manual Bront setup detected. See docs/configuration.md before switching")
					}
				}
			}
			b.Settings = defaults()
			if prefix != "" && !strings.HasSuffix(prefix, "\n") {
				prefix += "\n"
			}
			suffix = "\n"
		}
		// The Rex server can have a much shorter PATH than this installer.
		cli, e := exec.LookPath("rex")
		if e != nil {
			return e
		}
		b.Rex, e = filepath.Abs(cli)
		if e != nil {
			return e
		}
		b.Config = path
		if b.Binary, err = deploy(path); err != nil {
			return err
		}
		if err = save(b.Settings); err != nil {
			return err
		}
		fmt.Println("Bront installed. Open the Rex command palette and search for Bront.")
		fmt.Println("Executable:", b.Binary)
	}
	return nil
}

func replace(ctx context.Context, path, original, next string, mode os.FileMode, op string) error {
	lock := path + ".bront-lock"
	if err := os.Mkdir(lock, 0700); err != nil {
		return fmt.Errorf("cannot lock config for update: %w", err)
	}
	defer os.Remove(lock)
	tmp, err := stage(path, next, mode)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	check, err := rex(ctx, "config", "check", tmp)
	if err != nil {
		return err
	}
	if check.has("bront_preferences") != (op != "uninstall") {
		return errors.New("Rex did not load the expected Bront actions")
	}
	current, m, err := read(path)
	if err != nil {
		return err
	}
	if current != original || m != mode {
		return errors.New("Rex configuration changed. Reopen Bront preferences")
	}
	// Reloading from a Rex action cancels the action. The live handler
	// applies this single flag in memory once its checked write succeeds.
	if op == "reorder-mode" {
		if !check.has("bront_reorder") {
			return errors.New("missing Bront reorder action")
		}
		if original == next {
			return nil
		}
		return os.Rename(tmp, path)
	}
	existed := true
	if _, e := os.Stat(path); os.IsNotExist(e) {
		existed = false
	}
	backup := ""
	if original != next {
		if existed {
			backup, err = stage(path, original, mode)
			if err != nil {
				return err
			}
		}
		if err = os.Rename(tmp, path); err != nil {
			return err
		}
	}
	_, err = rex(ctx, "config", "reload")
	if err == nil {
		var active report
		active, err = rex(ctx, "keymap")
		if err == nil && active.has("bront_preferences") != (op != "uninstall") {
			err = errors.New("running Rex server uses another configuration")
		}
	}
	if err != nil && original != next {
		// Never roll back over an intervening edit.
		current, _, readErr := read(path)
		if readErr != nil || current != next {
			return fmt.Errorf("%w. Configuration changed, check %s and backup %s", err, path, backup)
		}
		var restore error
		if existed {
			restore = os.Rename(backup, path)
		} else {
			restore = os.Remove(path)
		}
		if restore != nil {
			return fmt.Errorf("%w. Restore failed: %v. Backup %s", err, restore, backup)
		}
		if _, e := rex(context.WithoutCancel(ctx), "config", "reload"); e != nil {
			return fmt.Errorf("%w. File restored, check Rex and reload", err)
		}
		return fmt.Errorf("%w. Previous configuration restored", err)
	}
	if backup != "" {
		if strings.Contains(original, begin) {
			os.Remove(backup)
		} else {
			fmt.Fprintln(os.Stderr, "Previous Rex configuration:", backup)
		}
	}
	return err
}
