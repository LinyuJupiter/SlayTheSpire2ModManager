package mods

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallFromExtractedTree_FlatRootFiles(t *testing.T) {
	modsRoot := t.TempDir()
	ext := t.TempDir()
	manifest := `{"id":"flat_pack","name":"n","version":"1","has_pck":false,"has_dll":true,"affects_gameplay":false}`
	if err := os.WriteFile(filepath.Join(ext, "flat_pack.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ext, "flat_pack.dll"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	installed, err := InstallFromExtractedTree(ext, modsRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0].Manifest.ID != "flat_pack" {
		t.Fatalf("installed=%+v", installed)
	}
	ov, err := ListInstalled(modsRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Mods) != 1 {
		t.Fatalf("mods=%d", len(ov.Mods))
	}
	if ov.Mods[0].Manifest.ID != "flat_pack" {
		t.Fatalf("id %q", ov.Mods[0].Manifest.ID)
	}
}

func TestInstallFromExtractedTree_NestedTwoFolders(t *testing.T) {
	modsRoot := t.TempDir()
	ext := t.TempDir()
	inner := filepath.Join(ext, "Outer", "Inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"nested_two","name":"n","version":"1","has_pck":false,"has_dll":true,"affects_gameplay":false}`
	if err := os.WriteFile(filepath.Join(inner, "nested_two.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "nested_two.dll"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	installed, err := InstallFromExtractedTree(ext, modsRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0].Manifest.ID != "nested_two" {
		t.Fatalf("installed=%+v", installed)
	}
	ov, err := ListInstalled(modsRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Mods) != 1 {
		t.Fatalf("mods=%d", len(ov.Mods))
	}
	if ov.Mods[0].Manifest.ID != "nested_two" {
		t.Fatalf("id %q", ov.Mods[0].Manifest.ID)
	}
}

func TestInstallFromExtractedTree_BuildImportResultAndMerge(t *testing.T) {
	modsRoot := t.TempDir()
	ext1 := t.TempDir()
	man1 := `{"id":"demo_mod","name":"Demo Mod","author":"Alice","version":"1.0.0","has_pck":false,"has_dll":true,"affects_gameplay":false}`
	if err := os.WriteFile(filepath.Join(ext1, "demo_mod.json"), []byte(man1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ext1, "demo_mod.dll"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	installed1, err := InstallFromExtractedTree(ext1, modsRoot)
	if err != nil {
		t.Fatal(err)
	}
	res1 := BuildImportResult(`C:\downloads\demo-1.0.0.zip`, modsRoot, installed1)
	if res1.ArchiveName != "demo-1.0.0.zip" || len(res1.Mods) != 1 {
		t.Fatalf("res1=%+v", res1)
	}
	if res1.Mods[0].MergedIntoExisting {
		t.Fatalf("expected new mod, got merged=true")
	}
	if res1.Mods[0].ManifestFile != "demo_mod.json" || res1.Mods[0].Disabled {
		t.Fatalf("unexpected mod meta: %+v", res1.Mods[0])
	}

	ext2 := t.TempDir()
	man2 := `{"id":"demo_mod","name":"Demo Mod","author":"Alice","version":"2.0.0","has_pck":false,"has_dll":true,"affects_gameplay":false}`
	if err := os.WriteFile(filepath.Join(ext2, "demo_mod.json"), []byte(man2), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ext2, "demo_mod.dll"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	installed2, err := InstallFromExtractedTree(ext2, modsRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeLayout(modsRoot); err != nil {
		t.Fatal(err)
	}
	res2 := BuildImportResult(`C:\downloads\demo-2.0.0.zip`, modsRoot, installed2)
	if len(res2.Mods) != 1 || !res2.Mods[0].MergedIntoExisting {
		t.Fatalf("expected merged=true, got %+v", res2.Mods)
	}
	if res2.Mods[0].Disabled {
		t.Fatalf("expected newer version enabled, got disabled=true")
	}
}
