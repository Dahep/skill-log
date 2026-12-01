// Package template resolves the usage-log templates, their provenance state, and
// the binary path.
package template

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Dahep/skill-log/internal/assets"
	"github.com/Dahep/skill-log/internal/document"
	"github.com/Dahep/skill-log/internal/format"
	"github.com/Dahep/skill-log/internal/settings"
)

const seededDirName = "seeded-from"

type Template struct {
	Name    string
	Content string
	Source  string
	Hash    string
	Moved   bool
}

// ResolveDir returns the effective template directory: flag, environment, user
// directory.
func ResolveDir(flag string) string {
	if dir := strings.TrimSpace(flag); dir != "" {
		return settings.ExpandHome(dir)
	}
	if env := strings.TrimSpace(settings.EnvOrEmpty("SKILL_LOG_TEMPLATE_DIR")); env != "" {
		return settings.ExpandHome(env)
	}
	return settings.TemplatesDir()
}

func Load(name, templateDir string) (Template, error) {
	out := Template{Name: name, Source: "shipped"}
	if templateDir != "" {
		candidate := format.JoinPath(templateDir, name)
		if format.IsRegularFile(candidate) {
			content, err := format.ReadText(candidate)
			if err != nil {
				return out, errors.New("cannot read template " + candidate + ": " + err.Error())
			}
			out.Content = content
			out.Source = candidate
		}
	}
	if out.Source == "shipped" {
		content, err := assets.Shipped(name)
		if err != nil {
			return out, err
		}
		out.Content = content
	}
	out.Hash = document.Hash(out.Content)
	if out.Source != "shipped" {
		seeded := readSeeded(name)
		if seeded != "" {
			shipped, err := assets.Shipped(name)
			if err != nil {
				return out, err
			}
			out.Moved = seeded != document.Hash(shipped)
		}
	}
	return out, nil
}

// LoadValidated is the effective-template composition: load the template, then
// validate it. The first error answers.
func LoadValidated(name, templateDir string) (Template, error) {
	loaded, err := Load(name, templateDir)
	if err != nil {
		return loaded, err
	}
	if err := document.ValidateTemplate(name, loaded.Content); err != nil {
		return loaded, err
	}
	return loaded, nil
}

// SeededPath is where the seeded-from record for name lives: under the state
// directory, never under the user config dir.
func SeededPath(name string) string {
	state := settings.StateDir()
	if state == "" {
		return ""
	}
	return format.JoinPath(format.JoinPath(state, seededDirName), name)
}

func readSeeded(name string) string {
	path := SeededPath(name)
	if path == "" || !format.IsRegularFile(path) {
		return ""
	}
	text, err := format.ReadText(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(text)
}

func WriteSeeded(name, hashValue string) error {
	state := settings.StateDir()
	if state == "" {
		return errors.New("cannot resolve state directory: HOME and XDG_STATE_HOME are unset")
	}
	dir := format.JoinPath(state, seededDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return format.WriteText(SeededPath(name), hashValue+"\n")
}

func ClearSeeded(name string) {
	path := SeededPath(name)
	if path != "" && format.IsRegularFile(path) {
		_ = os.Remove(path)
	}
}

func ResolvedCommand() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		if real := format.ResolvePath(exe); real != "" {
			return real
		}
		return exe
	}
	program := os.Args[0]
	if !strings.Contains(program, "/") {
		program = findInPath(program)
	}
	if real := format.ResolvePath(program); real != "" {
		return real
	}
	return program
}

func findInPath(program string) string {
	for _, entry := range filepath.SplitList(settings.EnvOrEmpty("PATH")) {
		if entry == "" {
			continue
		}
		candidate := entry + "/" + program
		// A directory named like the program can appear earlier on PATH.
		if format.IsRegularFile(candidate) && format.IsExecutable(candidate) {
			return candidate
		}
	}
	return program
}
