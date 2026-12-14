package install

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// HerdrTemplates installs local Herdr Core launch templates. An existing
// template may be personal, so the setup never overwrites it.
func HerdrTemplates(dir string) (installed, existing []string, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	templates := []struct {
		name, description, command string
	}{
		{"takt-claude", "Claude Code in a Takt session", "takt agent --name claude -- claude"},
		{"takt-codex", "Codex in a Takt session", "takt agent --name codex -- codex --no-daemon"},
	}
	for _, template := range templates {
		path := filepath.Join(dir, template.name+".md")
		content := fmt.Sprintf("---\nname: %s\ndescription: %s\ncommand: %s\n---\n", template.name, template.description, template.command)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			existing = append(existing, path)
			continue
		}
		if err != nil {
			return installed, existing, err
		}
		_, err = io.WriteString(f, content)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
			return installed, existing, err
		}
		installed = append(installed, path)
	}
	return installed, existing, nil
}
