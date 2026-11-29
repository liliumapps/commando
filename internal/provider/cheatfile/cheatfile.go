// Package cheatfile provides a Provider backed by local/parent-folder cheat
// files (.commando.toml and .commando/*.toml), the user's global cheats
// directory, and the cheat sources in sources.toml.
package cheatfile

import (
	"errors"

	"github.com/liliumapps/commando/internal/config"
	"github.com/liliumapps/commando/internal/entry"
	"github.com/liliumapps/commando/internal/provider"
	"github.com/liliumapps/commando/internal/sources"
)

// Provider surfaces cheat-file entries. It reloads on each call so that edits to
// cheat files take effect without restarting the tool.
type Provider struct {
	paths        config.Paths
	trustedPaths []string
}

// New returns a cheatfile provider reading from the given paths and trusting
// local cheat files under trustedPaths.
func New(paths config.Paths, trustedPaths ...[]string) *Provider {
	var trusted []string
	if len(trustedPaths) > 0 {
		trusted = trustedPaths[0]
	}
	return &Provider{
		paths:        paths,
		trustedPaths: trusted,
	}
}

// Name implements provider.Provider.
func (p *Provider) Name() string { return "cheatfile" }

// Entries implements provider.Provider. Local and parent-folder cheats under
// trusted_paths are loaded first (closest directory wins on duplicate stable
// ids), followed by global user cheats and configured git cheat sources.
func (p *Provider) Entries(pctx provider.Context) ([]entry.Entry, error) {
	localEntries, localErr := loadLocalCheats(pctx.Cwd, p.trustedPaths)
	globalEntries, globalErr := sources.LoadCheats(p.paths)

	if len(localEntries) == 0 {
		return globalEntries, errors.Join(localErr, globalErr)
	}

	seen := make(map[string]bool, len(localEntries))
	for _, e := range localEntries {
		if e.StableID != "" {
			seen[e.StableID] = true
		}
	}

	out := make([]entry.Entry, 0, len(localEntries)+len(globalEntries))
	out = append(out, localEntries...)
	for _, e := range globalEntries {
		if e.StableID != "" && seen[e.StableID] {
			continue
		}
		out = append(out, e)
	}
	return out, errors.Join(localErr, globalErr)
}
