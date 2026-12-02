// Package settings resolves the writer's context: where the store lives, when a
// row happened, which machine wrote it, the git detection, the opt-in adapters.
package settings

import (
	"os"
	"strings"
)

// EnvOrEmpty returns the value of an environment variable, or an empty string.
func EnvOrEmpty(name string) string {
	return os.Getenv(name)
}

// ExpandHome expands a leading `~` to the user's home. `~` alone is the home
// directory; `~/x` is `x` inside it.
func ExpandHome(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	home := os.Getenv("HOME")
	if home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return home + path[1:]
	}
	return path
}

// DefaultDB is the store path when nothing overrides it. The directory is never
// created here: a read must not change the machine.
func DefaultDB() string {
	state := StateDir()
	if state == "" {
		return ""
	}
	return state + "/skills.db"
}

// ResolveDB is the store path: --db first, then SKILL_LOG_DB, then the default.
func ResolveDB(flag string) string {
	if flag != "" {
		return ExpandHome(flag)
	}
	if env := os.Getenv("SKILL_LOG_DB"); env != "" {
		return ExpandHome(env)
	}
	return DefaultDB()
}

// ResolveSkillsDir is the skills directory the skills-name guard checks:
// --skills-dir first, then SKILL_LOG_SKILLS_DIR, both home-expanded. An empty
// answer means no guard.
func ResolveSkillsDir(flag string) string {
	if dir := strings.TrimSpace(flag); dir != "" {
		return ExpandHome(dir)
	}
	return ExpandHome(strings.TrimSpace(os.Getenv("SKILL_LOG_SKILLS_DIR")))
}

// StateDir is the per-machine skill-log state directory: where the seeded template
// record lives, beside the store.
func StateDir() string {
	state := stateDir()
	if state == "" {
		return ""
	}
	return state + "/skill-log"
}

// UserConfigDir is the directory the user may edit: the templates and the
// seeded-from record's sibling.
func UserConfigDir() string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		home := homeDir()
		if home == "" {
			return ""
		}
		config = home + "/.config"
	}
	return config + "/skill-log"
}

func TemplatesDir() string {
	config := UserConfigDir()
	if config == "" {
		return ""
	}
	return config + "/templates"
}

func stateDir() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home := homeDir()
		if home == "" {
			return ""
		}
		state = home + "/.local/state"
	}
	return state
}

func homeDir() string {
	if home := os.Getenv("HOME"); home != "" {
		return home
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
