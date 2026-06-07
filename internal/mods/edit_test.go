package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveEdits_MultiVersionSameID(t *testing.T) {
	modsRoot := t.TempDir()
	slug := filepath.Join(modsRoot, "demo_mod")
	v1 := filepath.Join(slug, "1.0.0")
	v2 := filepath.Join(slug, "2.0.0")
	for _, dir := range []string{v1, v2} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"id":"demo_mod","name":"old","description":"d","version":"1","has_pck":false,"has_dll":true,"affects_gameplay":false}`
	if err := os.WriteFile(filepath.Join(v1, "demo_mod.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v2, "demo_mod.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	err := SaveEdits(modsRoot, ModEditPayload{
		FolderName:       "demo_mod/1.0.0",
		NewFolderName:    "demo_mod/1.0.0",
		LayoutNormalized: true,
		ManifestFile:     "demo_mod.json",
		ID:               "demo_mod",
		Name:             "updated",
		Description:      "new desc",
		AffectsGameplay:  true,
	})
	if err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(filepath.Join(v1, "demo_mod.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if !strings.Contains(text, `"updated"`) || !strings.Contains(text, `"new desc"`) || !strings.Contains(text, `"affects_gameplay": true`) {
		t.Fatalf("manifest not updated: %s", b)
	}
}
