package config

import (
	"path/filepath"
	"testing"
)

func TestAppPathsUsePPProxyDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir() error = %v", err)
	}
	wantDir := filepath.Join(home, ".pp-proxy")
	if dir != wantDir {
		t.Fatalf("Dir() = %q, want %q", dir, wantDir)
	}

	cfgPath, err := Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	wantConfig := filepath.Join(wantDir, "config.json")
	if cfgPath != wantConfig {
		t.Fatalf("Path() = %q, want %q", cfgPath, wantConfig)
	}

	routePath, err := FilePath("routes.json")
	if err != nil {
		t.Fatalf("FilePath() error = %v", err)
	}
	wantRoute := filepath.Join(wantDir, "routes.json")
	if routePath != wantRoute {
		t.Fatalf("FilePath(routes.json) = %q, want %q", routePath, wantRoute)
	}
}
