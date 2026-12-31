//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

func setFakePrgname(t *testing.T, fn func() ptr) {
	t.Helper()
	prev := gGetPrgname
	gGetPrgname = fn
	t.Cleanup(func() { gGetPrgname = prev })
}

func fakePrgnameString(s string) func() ptr {
	buf := append([]byte(s), 0)
	return func() ptr { return ptr(unsafe.Pointer(&buf[0])) }
}

func TestAutostartEntryBeforeInit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	setFakePrgname(t, nil)

	const id = "com.example.app"
	var a appController
	if a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
		t.Fatal("opens at login before SetOpenAtLogin")
	}
	if err := a.SetOpenAtLogin(true, id, "My App", "--mygo-opened-at-login"); err != nil {
		t.Fatal(err)
	}
	entries, err := filepath.Glob(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart", "*.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want := desktopName(filepath.Base(exe)) + ".desktop"
	if len(entries) != 1 || filepath.Base(entries[0]) != want {
		t.Fatalf("autostart entries = %q, want single %q", entries, want)
	}
	if !a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
		t.Error("OpenAtLogin = false after SetOpenAtLogin(true)")
	}
	if err := a.SetOpenAtLogin(false, id, "My App", "--mygo-opened-at-login"); err != nil {
		t.Fatal(err)
	}
	if a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
		t.Error("OpenAtLogin = true after SetOpenAtLogin(false)")
	}
}

func TestAutostartEntryUsesProgramName(t *testing.T) {
	const id = "com.example.app"
	var a appController

	for _, tc := range []struct {
		name    string
		prgname func() ptr
		want    string
	}{
		{"slug", fakePrgnameString("my-app"), "my-app.desktop"},
		{"custom prgname", fakePrgnameString("org.example.Custom"), "org.example.Custom.desktop"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			setFakePrgname(t, tc.prgname)

			if err := a.SetOpenAtLogin(true, id, "My App", "--mygo-opened-at-login"); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart")
			entries, err := filepath.Glob(filepath.Join(dir, "*.desktop"))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || filepath.Base(entries[0]) != tc.want {
				t.Fatalf("autostart entries = %q, want single %q", entries, tc.want)
			}
			data, err := os.ReadFile(entries[0])
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "Name=My App\n") || !strings.Contains(string(data), `" --mygo-opened-at-login`) {
				t.Errorf("unexpected autostart entry:\n%s", data)
			}
			if !a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
				t.Error("OpenAtLogin = false after SetOpenAtLogin(true)")
			}
			if err := os.WriteFile(entries[0], append(data, "Hidden=true\n"...), 0o644); err != nil {
				t.Fatal(err)
			}
			if a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
				t.Error("OpenAtLogin = true with Hidden=true")
			}
			if err := a.SetOpenAtLogin(false, id, "My App", "--mygo-opened-at-login"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(entries[0]); !os.IsNotExist(err) {
				t.Errorf("entry still exists after SetOpenAtLogin(false): %v", err)
			}
		})
	}

	t.Run("null prgname falls back to executable", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		setFakePrgname(t, func() ptr { return 0 })

		if err := a.SetOpenAtLogin(true, id, "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		want := desktopName(filepath.Base(exe)) + ".desktop"
		entries, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart", "*.desktop"))
		if len(entries) != 1 || filepath.Base(entries[0]) != want {
			t.Fatalf("autostart entries = %q, want single %q", entries, want)
		}
	})
}

func TestAutostartEntryLegacyMigration(t *testing.T) {
	const id = "com.example.app"
	var a appController

	t.Run("enable migrates and removes legacy entry", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		setFakePrgname(t, fakePrgnameString("my-app"))

		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		legacy := filepath.Join(dir, id+".desktop")
		entry := "[Desktop Entry]\nType=Application\nName=My App\nExec=\"/opt/my-app/my-app\" --mygo-opened-at-login\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
		if err := os.WriteFile(legacy, []byte(entry), 0o644); err != nil {
			t.Fatal(err)
		}
		if !a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
			t.Fatal("OpenAtLogin = false for existing legacy entry")
		}
		if err := a.SetOpenAtLogin(true, id, "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		entries, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
		if len(entries) != 1 || filepath.Base(entries[0]) != "my-app.desktop" {
			t.Fatalf("autostart entries after migration = %q, want single my-app.desktop", entries)
		}
	})

	t.Run("disable removes legacy entry", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		setFakePrgname(t, fakePrgnameString("my-app"))

		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		legacy := filepath.Join(dir, id+".desktop")
		if err := os.WriteFile(legacy, []byte("[Desktop Entry]\nType=Application\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := a.SetOpenAtLogin(false, id, "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			t.Errorf("legacy entry still exists after SetOpenAtLogin(false): %v", err)
		}
		if a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
			t.Error("OpenAtLogin = true after disabling legacy entry")
		}
	})

	t.Run("hidden legacy entry reports false", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		setFakePrgname(t, fakePrgnameString("my-app"))

		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".desktop"), []byte("[Desktop Entry]\nHidden=true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
			t.Error("OpenAtLogin = true when legacy entry has Hidden=true")
		}
	})

	t.Run("hidden current entry does not fall back to legacy", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		setFakePrgname(t, fakePrgnameString("my-app"))

		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "my-app.desktop"), []byte("[Desktop Entry]\nHidden=true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".desktop"), []byte("[Desktop Entry]\nX-GNOME-Autostart-enabled=true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if a.OpenAtLogin(id, "My App", "--mygo-opened-at-login") {
			t.Error("OpenAtLogin = true when current entry has Hidden=true")
		}
	})

	t.Run("empty id does not touch dotfile", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		setFakePrgname(t, fakePrgnameString("my-app"))

		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		dot := filepath.Join(dir, ".desktop")
		if err := os.WriteFile(dot, []byte("[Desktop Entry]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := a.SetOpenAtLogin(true, "", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if err := a.SetOpenAtLogin(false, "", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dot); err != nil {
			t.Errorf(".desktop should be untouched when id is empty: %v", err)
		}
	})
}
