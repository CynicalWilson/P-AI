package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// legacyFixture makes an old store with one model and one runtime, and a slim bundle that needs both.
func legacyFixture(t *testing.T) (old, bundle string, p *Package) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("PAI_HOME", "")
	t.Setenv("LOCALAPPDATA", root)   // Windows
	t.Setenv("XDG_CACHE_HOME", root) // Linux
	old = filepath.Join(root, legacyStore)
	put := func(path, body string) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(old, "models", "m.gguf"), "model")
	put(filepath.Join(old, "runtime", "rt", "cpu", exeName("llama-server")), "srv")
	put(filepath.Join(old, "runtime", "rt", "cpu", "ggml.dll"), "g")
	bundle = t.TempDir()
	put(filepath.Join(bundle, "package.json"), `{"package_version":"0.2.0","api":1,
		"runtime":{"id":"rt","backends":["cpu"]},
		"models":[{"id":"m","role":"main","file":"m.gguf","size":5,"url":"http://127.0.0.1:1/m.gguf"}]}`)
	p, err := readPackage(bundle)
	if err != nil {
		t.Fatal(err)
	}
	return old, bundle, p
}

func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

func TestInstallLinksLegacyStore(t *testing.T) {
	old, bundle, p := legacyFixture(t)
	if err := Install(bundle, "app"); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{filepath.Join("models", "m.gguf"),
		filepath.Join("runtime", "rt", "cpu", exeName("llama-server")), filepath.Join("runtime", "rt", "cpu", "ggml.dll")} {
		if !sameFile(t, filepath.Join(old, rel), homePath(rel)) {
			t.Errorf("%s is not linked from the old store", rel)
		}
	}
	if len(missingModels(p)) != 0 {
		t.Error("the model should count as installed")
	}
	// Purging the new store must leave the old one usable.
	if err := Uninstall("app", true); err != nil {
		t.Fatal(err)
	}
	if fileSize(filepath.Join(old, "models", "m.gguf")) != 5 {
		t.Error("purging the new store damaged the old one")
	}
}

func TestLegacyModelOfWrongSizeIsIgnored(t *testing.T) {
	old, bundle, p := legacyFixture(t)
	os.WriteFile(filepath.Join(old, "models", "m.gguf"), []byte("truncated model"), 0o644)
	if err := Install(bundle, ""); err != nil {
		t.Fatal(err)
	}
	if len(missingModels(p)) != 1 {
		t.Error("a model of the wrong size must not be adopted")
	}
}

func TestLegacyModelWithWrongHashIsReplacedFromBundle(t *testing.T) {
	old, bundle, _ := legacyFixture(t)
	good := []byte("RIGHT")
	sum := sha256.Sum256(good)
	b, _ := os.ReadFile(filepath.Join(bundle, "package.json"))
	b = bytes.Replace(b, []byte(`"size":5`), []byte(`"size":5,"sha256":"`+hex.EncodeToString(sum[:])+`"`), 1)
	os.WriteFile(filepath.Join(bundle, "package.json"), b, 0o644)
	os.MkdirAll(filepath.Join(bundle, "models"), 0o755)
	os.WriteFile(filepath.Join(bundle, "models", "m.gguf"), good, 0o644)
	os.WriteFile(filepath.Join(old, "models", "m.gguf"), []byte("WRONG"), 0o644)
	if err := Install(bundle, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(homePath("models", "m.gguf")); string(got) != "RIGHT" {
		t.Errorf("store has %q, want the bundle's model", got)
	}
	// With a matching hash the old file is linked.
	os.Remove(homePath("models", "m.gguf"))
	os.WriteFile(filepath.Join(old, "models", "m.gguf"), good, 0o644)
	if err := Install(bundle, ""); err != nil {
		t.Fatal(err)
	}
	if !sameFile(t, filepath.Join(old, "models", "m.gguf"), homePath("models", "m.gguf")) {
		t.Error("a model with the right hash should be linked")
	}
}

func TestLegacyIgnoredWithCustomHome(t *testing.T) {
	_, bundle, p := legacyFixture(t)
	t.Setenv("PAI_HOME", t.TempDir())
	if err := Install(bundle, ""); err != nil {
		t.Fatal(err)
	}
	if len(missingModels(p)) != 1 {
		t.Error("PAI_HOME stores must stay separate from the old store")
	}
}

func TestFetchToBundleCopiesFromLegacy(t *testing.T) {
	old, bundle, _ := legacyFixture(t)
	if err := Fetch(bundle, true, FetchOptions{}); err != nil {
		t.Fatalf("fetch should copy from the old store, not download: %v", err)
	}
	got := filepath.Join(bundle, "models", "m.gguf")
	if fileSize(got) != 5 || sameFile(t, got, filepath.Join(old, "models", "m.gguf")) {
		t.Error("the bundle should hold its own copy")
	}
}
