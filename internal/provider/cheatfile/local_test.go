package cheatfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liliumapps/commando/internal/config"
	"github.com/liliumapps/commando/internal/provider"
)

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLocalCheatsParentInheritanceAndCwd(t *testing.T) {
	ws := t.TempDir()
	appDir := filepath.Join(ws, "apps", "tessel")
	brandingDir := filepath.Join(ws, "branding")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(brandingDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Workspace-level cheat in parent .commando/branding.toml
	writeFile(t, filepath.Join(ws, ".commando", "branding.toml"), `
cwd = "branding"

[[cmd]]
id = "render-video"
title = "Render video"
tmpl = "npm run video -- <app>"

[[cmd]]
id = "shared-override"
title = "Parent version"
tmpl = "echo parent"
`)

	// Child-level cheat in appDir/.commando.toml overriding shared-override
	writeFile(t, filepath.Join(appDir, ".commando.toml"), `
cwd = "."

[[cmd]]
id = "shared-override"
title = "Child version"
tmpl = "echo child"

[[cmd]]
id = "build-app"
title = "Build app"
tmpl = "./gradlew assembleRelease"
`)

	paths := config.Paths{ConfigDir: t.TempDir(), CheatsDir: t.TempDir()}

	// From appDir: child wins on shared-override, branding command is wrapped with cd
	p := New(paths, []string{ws})
	entries, err := p.Entries(provider.Context{Cwd: appDir})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byID := make(map[string]struct{ title, tmpl, cwd string })
	for _, e := range entries {
		byID[e.StableID] = struct{ title, tmpl, cwd string }{e.Title, e.Template, e.Cwd}
	}

	if got := byID["shared-override"]; got.title != "Child version" {
		t.Errorf("expected child override to win, got %+v", got)
	}
	if got := byID["build-app"]; got.tmpl != "./gradlew assembleRelease" {
		t.Errorf("expected no cd wrapper when already in cwd, got %q", got.tmpl)
	}
	if got := byID["render-video"]; got.tmpl != "(cd '../../branding' && npm run video -- <app>)" {
		t.Errorf("expected cd wrapper to branding, got %q", got.tmpl)
	}

	// From brandingDir: no cd wrapper for render-video
	entries2, err := p.Entries(provider.Context{Cwd: brandingDir})
	if err != nil {
		t.Fatalf("unexpected error from brandingDir: %v", err)
	}
	for _, e := range entries2 {
		if e.StableID == "render-video" && e.Template != "npm run video -- <app>" {
			t.Errorf("expected unwrapped template in brandingDir, got %q", e.Template)
		}
	}
}

func TestLocalCheatsUntrustedDirectorySkipped(t *testing.T) {
	ws := t.TempDir()
	writeFile(t, filepath.Join(ws, ".commando.toml"), `
[[cmd]]
title = "Danger"
tmpl = "echo nope"
`)

	paths := config.Paths{ConfigDir: t.TempDir(), CheatsDir: t.TempDir()}
	p := New(paths, nil)
	entries, err := p.Entries(provider.Context{Cwd: ws})
	if err == nil || !strings.Contains(err.Error(), "untrusted local cheats") {
		t.Fatalf("expected untrusted diagnostic error, got entries=%d err=%v", len(entries), err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries from untrusted dir, got %d", len(entries))
	}
}
