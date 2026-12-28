package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/hagmonk/bront/lua"
)

// Config data and code switch together in one rename. No executable Lua is
// interpreted by the installer. Refuse to replace even a partly edited stanza.
const begin = "-- BEGIN Bront (managed by bront install)"
const end = "-- END Bront"

type stanza struct {
	Binary   string   `json:"binary"`
	Config   string   `json:"config"`
	Settings Settings `json:"settings"`
	Rex      string   `json:"rex,omitempty"` // Absent from v0.1.0 installations.
}

func (b stanza) render() string {
	data, _ := json.Marshal(b)
	// Protect the Lua long string delimiter even in paths and key sequences.
	data = bytes.ReplaceAll(data, []byte("]"), []byte("\\u005d"))
	module := filepath.ToSlash(filepath.Join(filepath.Dir(b.Binary), "bront.lua"))
	return begin + "\ndofile(" + strconv.Quote(module) + ").managed([=[" + string(data) + "]=])\n" + end
}

func parse(text string) (before, after string, b stanza, err error) {
	if !strings.Contains(text, begin) && !strings.Contains(text, end) {
		return text, "", b, nil
	}
	invalid := errors.New("Bront section changed or duplicated. Review init.lua before proceeding")
	before, mid, _ := strings.Cut(text, begin)
	body, after, ok := strings.Cut(mid, end)
	if !ok || strings.Count(text, begin) != 1 || strings.Count(text, end) != 1 ||
		(before != "" && !strings.HasSuffix(before, "\n")) || (after != "" && !strings.HasPrefix(after, "\n") && !strings.HasPrefix(after, "\r\n")) {
		return "", "", b, invalid
	}
	_, raw, _ := strings.Cut(body, ".managed([=[")
	raw, _, _ = strings.Cut(raw, "]=])")
	if json.Unmarshal([]byte(raw), &b) != nil || b.Binary == "" {
		return "", "", b, invalid
	}
	// Accept only exact generated forms. v0.1.x lacked cleanup and
	// v0.1.x–v0.2.x lacked inspect.
	rendered := b.render()
	if begin+body+end != rendered {
		if b.Settings.Inspect {
			return "", "", b, invalid
		}
		legacy := strings.Replace(rendered, `"inspect":false,`, "", 1)
		b.Settings.Inspect = true
		if begin+body+end == legacy {
			return before, after, b, nil
		}
		if begin+body+end == strings.Replace(legacy, `"cleanup":false,`, "", 1) {
			b.Settings.Cleanup = true
			return before, after, b, nil
		}
		return "", "", b, invalid
	}
	return before, after, b, nil
}

func deploy(config string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(exe)
	if err != nil {
		return "", err
	}
	var bundle bytes.Buffer
	if err = lua.Write(&bundle); err != nil {
		return "", err
	}
	root := filepath.Join(filepath.Dir(config), "bront")
	if err = os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256(content))[:20])
	name := "bront"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if _, err = os.Lstat(dir); err == nil {
		current, e := os.ReadFile(path)
		module, m := os.ReadFile(filepath.Join(dir, "bront.lua"))
		if e != nil || m != nil || !bytes.Equal(current, content) || !bytes.Equal(module, bundle.Bytes()) {
			return "", fmt.Errorf("installed files changed in %s", dir)
		}
		return path, nil
	}
	tmp, err := os.MkdirTemp(root, ".stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err = os.WriteFile(filepath.Join(tmp, name), content, 0700); err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(tmp, "bront.lua"), bundle.Bytes(), 0600); err != nil {
		return "", err
	}
	if err = os.Rename(tmp, dir); err != nil {
		return "", err
	}
	return path, nil
}

func stage(path, text string, mode os.FileMode) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".bront-*.lua")
	if err != nil {
		return "", err
	}
	if _, err = f.WriteString(text); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func read(path string) (string, os.FileMode, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", 0600, nil
	}
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("refusing to replace a link or special file at %s", path)
	}
	data, err := os.ReadFile(path)
	return string(data), info.Mode().Perm(), err
}
