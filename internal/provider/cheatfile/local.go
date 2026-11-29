package cheatfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/liliumapps/commando/internal/config"
	"github.com/liliumapps/commando/internal/entry"
	"github.com/liliumapps/commando/internal/resolve"
)

// LoadLocal walks upward from cwd (stopping before the user's home directory,
// or at filesystem root) and loads any `.commando.toml` or `.commando/*.toml`
// files in directories matched by trustedPaths.
func LoadLocal(cwd string, trustedPaths []string) ([]entry.Entry, error) {
	return loadLocalCheats(cwd, trustedPaths)
}

// loadLocalCheats walks upward from cwd (stopping before the user's home
// directory, or at filesystem root) and loads any `.commando.toml` or
// `.commando/*.toml` files in directories matched by trustedPaths.
//
// Closest directory wins on duplicate StableIDs. When a command sets `cwd`,
// it is resolved relative to the directory containing the local cheat file;
// if the user is not currently in that directory, the emitted template is
// wrapped in `(cd <rel> && <tmpl>)` while keeping a directory-independent
// StableID so remembered values and usage persist across subdirectories.
func loadLocalCheats(cwd string, trustedPaths []string) ([]entry.Entry, error) {
	if strings.TrimSpace(cwd) == "" {
		return nil, nil
	}
	start := normalizePath(cwd)
	home, _ := os.UserHomeDir()
	homeNorm := normalizePath(home)

	trusted := make([]string, 0, len(trustedPaths))
	for _, tp := range trustedPaths {
		if exp := expandTrusted(tp, home); exp != "" {
			trusted = append(trusted, exp)
		}
	}

	var entries []entry.Entry
	var errs []error
	seenIDs := make(map[string]bool)

	dir := start
	for {
		// Do not treat $HOME/.commando* as a workspace cheat; global cheats live
		// in $XDG_CONFIG_HOME/commando/cheats/.
		if homeNorm != "" && samePath(dir, homeNorm) {
			break
		}

		files := discoverLocalFiles(dir)
		if len(files) > 0 {
			if !isTrusted(dir, trusted) {
				errs = append(errs, fmt.Errorf("untrusted local cheats in %s (add to trusted_paths in config.toml)", dir))
			} else {
				for _, f := range files {
					data, err := os.ReadFile(f.path)
					if err != nil {
						errs = append(errs, fmt.Errorf("read %s: %w", f.path, err))
						continue
					}
					es, err := config.LoadCheatData(f.label, data)
					if err != nil {
						errs = append(errs, err)
						continue
					}
					for _, e := range es {
						if e.StableID != "" {
							if seenIDs[e.StableID] {
								continue
							}
							seenIDs[e.StableID] = true
						} else {
							// Anchor identity before any `(cd ... && ...)` wrapping so
							// frecency and remembered values stay identical from any subdir.
							e.StableID = "local:" + filepath.ToSlash(f.path) + "/" + e.ID()
						}

						e.Origin = f.origin
						if e.Cwd != "" {
							target := resolveCwd(dir, e.Cwd)
							e.Cwd = target
							if !samePath(target, start) {
								ref := shortDirRef(start, target)
								e.Template = fmt.Sprintf("(cd %s && %s)", resolve.ShellQuote(ref), e.Template)
							}
						}
						entries = append(entries, e)
					}
				}
			}
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return entries, errors.Join(errs...)
}

type localCheatFile struct {
	path   string
	label  string
	origin string
}

func discoverLocalFiles(dir string) []localCheatFile {
	var out []localCheatFile
	base := filepath.Base(dir)

	single := filepath.Join(dir, ".commando.toml")
	if info, err := os.Stat(single); err == nil && info.Mode().IsRegular() {
		out = append(out, localCheatFile{
			path:   single,
			label:  filepath.Join(base, ".commando.toml"),
			origin: base,
		})
	}

	subDir := filepath.Join(dir, ".commando")
	if entries, err := os.ReadDir(subDir); err == nil {
		var names []string
		for _, d := range entries {
			if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".toml") {
				names = append(names, d.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			stem := strings.TrimSuffix(name, filepath.Ext(name))
			out = append(out, localCheatFile{
				path:   filepath.Join(subDir, name),
				label:  filepath.Join(base, ".commando", name),
				origin: base + "/" + stem,
			})
		}
	}

	return out
}

func expandTrusted(raw, home string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if raw == "~" && home != "" {
		raw = home
	} else if (strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, `~\`)) && home != "" {
		raw = filepath.Join(home, raw[2:])
	}
	return normalizePath(raw)
}

func isTrusted(dir string, trusted []string) bool {
	for _, root := range trusted {
		if withinDir(dir, root) {
			return true
		}
	}
	return false
}

func resolveCwd(baseDir, rawCwd string) string {
	if filepath.IsAbs(rawCwd) {
		return normalizePath(rawCwd)
	}
	return normalizePath(filepath.Join(baseDir, rawCwd))
}

func shortDirRef(from, to string) string {
	p := to
	if rel, err := filepath.Rel(from, to); err == nil && len(rel) <= len(to) {
		p = rel
	}
	return filepath.ToSlash(p)
}

func normalizePath(p string) string {
	if p == "" {
		return ""
	}
	clean := filepath.Clean(filepath.FromSlash(p))
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}
	return clean
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func withinDir(dir, root string) bool {
	if samePath(dir, root) {
		return true
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
