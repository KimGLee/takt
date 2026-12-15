package panel

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

//go:embed desktop/mods/takt/main.js desktop/mods/takt/mod.json desktop/mods/takt/mark-*.svg tui/herdr-plugin.toml
var files embed.FS

func Configure(target string, install bool) error {
	var errs []error
	for _, kind := range []string{"desktop", "tui"} {
		if target != "" && target != kind {
			continue
		}
		if target == "" && kind == "tui" {
			if _, err := exec.LookPath("herdr"); errors.Is(err, exec.ErrNotFound) {
				if install {
					fmt.Fprintln(os.Stderr, "Herdr TUI is missing. Run takt panel install tui when it is available.")
				}
				continue
			}
		}
		if err := configure(kind, install); err != nil {
			errs = append(errs, fmt.Errorf("Herdr %s: %w", kind, err))
		}
	}
	return errors.Join(errs...)
}

func configure(kind string, install bool) error {
	var path string
	source := "desktop/mods/takt"
	if kind == "desktop" {
		base := os.Getenv("HERDR_APP_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			base = filepath.Join(home, ".config", "herdr-app")
		}
		path = filepath.Join(base, "mods", "takt")
	} else {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		path = filepath.Join(base, "takt", "herdr-tui")
		source = "tui"
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("need an absolute config folder")
	}
	bundle, err := fs.Sub(files, source)
	if err != nil {
		return err
	}
	linked := false
	if kind == "tui" {
		existing, err := linkedPlugin()
		if err != nil {
			return err
		}
		if existing != "" {
			if filepath.Clean(existing) != path {
				return fmt.Errorf("a different Takt plugin is already linked at %s", existing)
			}
			linked = true
		}
	}
	if err := syncBundle(path, bundle, install, func() error {
		if linked {
			return plugin("unlink", "takt")
		}
		return nil
	}); err != nil {
		return err
	}
	if install && kind == "tui" && !linked {
		if err := plugin("link", path, "--enabled"); err != nil {
			return err
		}
	}
	if install {
		fmt.Printf("Installed Takt for Herdr %s in %s\n", kind, path)
	} else {
		fmt.Printf("Removed Takt for Herdr %s\n", kind)
	}
	return nil
}

func plugin(args ...string) error {
	c := exec.Command("herdr", append([]string{"plugin"}, args...)...)
	if err := c.Run(); err != nil {
		return fmt.Errorf("herdr plugin %s failed. Start Herdr TUI and retry: %w", args[0], err)
	}
	return nil
}

func linkedPlugin() (string, error) {
	out, err := exec.Command("herdr", "plugin", "list", "--json").Output()
	if err != nil {
		return "", fmt.Errorf("install Herdr TUI before linking its plugin: %w", err)
	}
	var resp struct {
		Result struct {
			Plugins []struct {
				ID   string `json:"plugin_id"`
				Root string `json:"plugin_root"`
			}
		}
	}
	if json.Unmarshal(out, &resp) != nil || resp.Result.Plugins == nil {
		return "", fmt.Errorf("cannot read the Herdr TUI plugin list")
	}
	for _, p := range resp.Result.Plugins {
		if p.ID == "takt" {
			if p.Root == "" {
				return "", fmt.Errorf("a Takt plugin is already registered")
			}
			return p.Root, nil
		}
	}
	return "", nil
}

// The digest tracks exactly which files this installer wrote. Refuse an
// upgrade or removal if a user edited them or already has a mod by this name.
const receipt = ".takt-installed"

func owned(path string, src []fs.DirEntry) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("not a folder: %s", path)
	}

	// Herdr writes editor support files into each mod. Ignore those when
	// checking ownership so an uninstalled mod can be installed again.
	marker := filepath.Join(path, receipt)
	fi, err := os.Lstat(marker)
	missing := errors.Is(err, os.ErrNotExist)
	for _, entry := range src {
		info, err := os.Lstat(filepath.Join(path, entry.Name()))
		if missing && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if missing || err != nil || !info.Mode().IsRegular() {
			return false, fmt.Errorf("leaving existing files at %s untouched", path)
		}
	}
	if missing {
		return false, nil
	}
	if err != nil || !fi.Mode().IsRegular() {
		return false, fmt.Errorf("unexpected installer receipt at %s", path)
	}
	digest, err := digestFiles(os.DirFS(path), src)
	got, readErr := os.ReadFile(marker)
	if err != nil || readErr != nil || !bytes.Equal(got, digest) {
		return false, fmt.Errorf("leaving edited files at %s untouched", path)
	}
	return true, nil
}

func syncBundle(path string, bundle fs.FS, install bool, unlink func() error) error {
	src, err := fs.ReadDir(bundle, ".")
	if err != nil {
		return err
	}
	installed, err := owned(path, src)
	if err != nil {
		return err
	}
	if !install {
		if unlink != nil {
			if err := unlink(); err != nil {
				return err
			}
		}
		if !installed {
			return nil
		}
		for _, e := range src {
			if err := os.Remove(filepath.Join(path, e.Name())); err != nil {
				return err
			}
		}
		if err := os.Remove(filepath.Join(path, receipt)); err != nil {
			return err
		}
		if rest, err := os.ReadDir(path); err != nil || len(rest) != 0 {
			return err
		}
		return os.Remove(path)
	}
	digest, err := digestFiles(bundle, src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	for _, e := range src {
		b, err := fs.ReadFile(bundle, e.Name())
		if err != nil {
			return err
		}
		if err := writeAtomic(path, e.Name(), b); err != nil {
			return err
		}
	}
	return writeAtomic(path, receipt, digest)
}

func digestFiles(fsys fs.FS, entries []fs.DirEntry) ([]byte, error) {
	h := sha256.New()
	for _, entry := range entries {
		name := entry.Name()
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(h, "%s %x\n", name, sha256.Sum256(b))
	}
	return []byte(fmt.Sprintf("%x\n", h.Sum(nil))), nil
}

func writeAtomic(dir, name string, b []byte) error {
	f, err := os.CreateTemp(dir, ".takt-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
