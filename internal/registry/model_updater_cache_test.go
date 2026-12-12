package registry

import (
	"os"
	"path/filepath"
	"testing"
)

func resetModelsCache(t *testing.T) {
	t.Helper()
	modelsCatalogStore.mu.Lock()
	prev := modelsCatalogStore.data
	modelsCatalogStore.mu.Unlock()
	modelsCacheMu.Lock()
	prevPath := modelsCachePath
	modelsCacheMu.Unlock()
	t.Cleanup(func() {
		modelsCatalogStore.mu.Lock()
		modelsCatalogStore.data = prev
		modelsCatalogStore.mu.Unlock()
		modelsCacheMu.Lock()
		modelsCachePath = prevPath
		modelsCacheMu.Unlock()
	})
}

func TestSetModelsCachePathLoadsValidCache(t *testing.T) {
	resetModelsCache(t)
	path := filepath.Join(t.TempDir(), "cache.json")
	if err := os.WriteFile(path, []byte(`{"claude":[{"id":"claude-cache-only"}],"gemini":[{"id":"g"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	SetModelsCachePath(path)
	got := getModels()
	if got == nil || len(got.Claude) != 1 || got.Claude[0].ID != "claude-cache-only" {
		t.Fatalf("cache not loaded into store: %+v", got)
	}
}

func TestSetModelsCachePathIgnoresInvalidCache(t *testing.T) {
	resetModelsCache(t)
	before := getModels()
	path := filepath.Join(t.TempDir(), "cache.json")
	// duplicate id inside one section: must be rejected like a remote catalog
	if err := os.WriteFile(path, []byte(`{"codex-team":[{"id":"dup"},{"id":"dup"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	SetModelsCachePath(path)
	if getModels() != before {
		t.Fatal("invalid cache replaced the current catalog")
	}
}

func TestSaveModelsCacheWritesAtomically(t *testing.T) {
	resetModelsCache(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	modelsCacheMu.Lock()
	modelsCachePath = path
	modelsCacheMu.Unlock()
	saveModelsCache([]byte(`{"claude":[{"id":"x"}]}`))
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != `{"claude":[{"id":"x"}]}` {
		t.Fatalf("cache content wrong: %q %v", data, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("cache perm %v, want 0600", info.Mode().Perm())
	}
}

func TestSaveModelsCacheNoopWithoutPath(t *testing.T) {
	resetModelsCache(t)
	modelsCacheMu.Lock()
	modelsCachePath = ""
	modelsCacheMu.Unlock()
	saveModelsCache([]byte(`{}`)) // must not panic or write anywhere
}
