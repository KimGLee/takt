package worker

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"takt.now/takt/internal/paths"
)

// Release binaries carry their own adapter. Development builds can
// instead use the worker owner's explicit TAKT_MXC path.
var bundledMXC, bundledCheck []byte

func mxcConfigured() bool {
	path := os.Getenv("TAKT_MXC")
	return path != "off" && (path != "" || len(bundledMXC) > 0)
}

func adapterPath() (string, error) {
	if path := os.Getenv("TAKT_MXC"); path != "" || len(bundledMXC) == 0 {
		if path == "off" {
			return "", fmt.Errorf("disabled by TAKT_MXC=off")
		}
		if !filepath.IsAbs(path) {
			return "", fmt.Errorf("MXC disabled or unavailable. Use a bundled release or an absolute TAKT_MXC helper path")
		}
		return path, nil
	}
	return unpackMXC(filepath.Join(paths.DefaultCacheDir(), "mxc"), bundledMXC, bundledCheck)
}

// Keep versions apart so an update never replaces a running executable.
// Concurrent workers publish a complete directory in a single rename.
// Check the bytes before use, even when the directory already exists.
func unpackMXC(root string, adapter, check []byte) (string, error) {
	if !filepath.IsAbs(root) || len(adapter) == 0 || runtime.GOOS == "windows" && len(check) == 0 {
		return "", fmt.Errorf("invalid MXC bundle or cache directory")
	}
	name := "takt-mxc"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	files := map[string][]byte{name: adapter}
	if len(check) > 0 {
		files["takt_mxc_check.exe"] = check
	}
	dir := filepath.Join(root, fmt.Sprintf("%.16x-%.16x", sha256.Sum256(adapter), sha256.Sum256(check)))
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		if err := os.MkdirAll(root, 0700); err != nil {
			return "", err
		}
		tmp, err := os.MkdirTemp(root, ".install-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		for file, b := range files {
			if err := os.WriteFile(filepath.Join(tmp, file), b, 0700); err != nil {
				return "", err
			}
		}
		if err := os.Rename(tmp, dir); err != nil {
			if _, existing := os.Lstat(dir); existing != nil {
				return "", err
			}
		}
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("invalid MXC directory %s", dir)
	}
	for file, b := range files {
		path := filepath.Join(dir, file)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(b)) {
			return "", fmt.Errorf("invalid MXC file %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, b) {
			return "", fmt.Errorf("MXC verification failed for %s", path)
		}
	}
	return filepath.Join(dir, name), nil
}
