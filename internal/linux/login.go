//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Starting at login follows the XDG autostart specification: a desktop
// entry in $XDG_CONFIG_HOME/autostart.

func autostartEntry(id string) string {
	return autostartPath(autostartName(id))
}

func autostartPath(name string) string {
	return filepath.Join(xdgDir("XDG_CONFIG_HOME", ".config"), "autostart", desktopName(name)+".desktop")
}

// autostartName returns the desktop entry name for the app: GLib's program
// name (which Init sets from the slug or executable, keeping any name the
// app set itself), else the executable's base name when called before Init,
// else id.
func autostartName(id string) string {
	if gGetPrgname != nil {
		if name := goStr(gGetPrgname()); name != "" {
			return name
		}
	}
	if exe, err := os.Executable(); err == nil {
		if base := filepath.Base(exe); base != "" && base != "." && base != string(filepath.Separator) {
			return base
		}
	}
	return id
}

// legacyAutostartEntry returns the pre-slug autostart entry named after the
// application id, or "" when it matches current or id is empty.
func legacyAutostartEntry(id, current string) string {
	if id == "" {
		return ""
	}
	if p := autostartPath(id); p != current {
		return p
	}
	return ""
}

func (a appController) SetOpenAtLogin(open bool, id, name, arg string) error {
	path := autostartEntry(id)
	legacy := legacyAutostartEntry(id, path)
	if !open {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if legacy != "" {
			if err := os.Remove(legacy); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	exe, err := executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	entry := "[Desktop Entry]\nType=Application\nName=" + entryString(name) + "\nExec=" + execArg(exe) + " " + arg +
		"\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
	if err := writeFileAtomic(path, []byte(entry)); err != nil {
		return err
	}
	if legacy != "" {
		if err := os.Remove(legacy); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (a appController) OpenAtLogin(id, name, arg string) bool {
	path := autostartEntry(id)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if legacy := legacyAutostartEntry(id, path); legacy != "" {
			data, err = os.ReadFile(legacy)
		}
	}
	if err != nil {
		return false
	}
	return autostartEnabled(data)
}

func autostartEnabled(data []byte) bool {
	for line := range strings.SplitSeq(string(data), "\n") {
		switch strings.TrimSpace(line) {
		case "Hidden=true", "X-GNOME-Autostart-enabled=false":
			return false // turned off in the desktop's settings
		}
	}
	return true
}

// OpenedAtLogin reports false: the autostart entry passes the login
// argument instead.
func (a appController) OpenedAtLogin() bool { return false }
