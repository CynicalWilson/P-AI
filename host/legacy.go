package main

import (
	"os"
	"path/filepath"
	"strings"
)

// legacyStore is the folder name of the shared store before the project was renamed to P-AI (up to v0.1.3).
const legacyStore = "PackagedIntelligence"

// legacyHome returns the old store next to the new one, or "" if there is none or PAI_HOME moves the store.
func legacyHome() string {
	if os.Getenv("PAI_HOME") != "" {
		return ""
	}
	old := filepath.Join(filepath.Dir(Home()), legacyStore)
	if !exists(old) {
		return ""
	}
	return old
}

// adoptLegacy hard-links models and runtimes the store is missing from the old store, so nothing is downloaded or
// stored twice. Models must match the manifest's sha256. The old store is left as it is: apps that ship a v0.1.x bundle still use it. Files that cannot be
// linked are skipped; the caller then copies or downloads them as usual.
func adoptLegacy(p *Package) {
	old := legacyHome()
	if old == "" {
		return
	}
	for _, m := range missingModels(p) {
		src, dst := filepath.Join(old, "models", m.File), homePath("models", m.File)
		if fileSize(src) != m.Size {
			continue
		}
		if m.SHA256 != "" { // once per upgrade; later installs find the model in the store
			if h, err := fileSHA256(src); err != nil || !strings.EqualFold(h, m.SHA256) {
				logf("adopt: model %s in %s does not match the manifest, not used (sha256 %s, error %v)", m.File, old, h, err)
				continue
			}
		}
		os.MkdirAll(filepath.Dir(dst), 0o755)
		os.Remove(dst) // a file of the wrong size
		if err := os.Link(src, dst); err != nil {
			logf("adopt: could not link model %s: %v", m.File, err)
			continue
		}
		logf("adopt: linked model %s from %s", m.File, old)
	}
	for _, be := range p.Runtime.Backends {
		src, dst := filepath.Join(old, "runtime", p.Runtime.ID, be), homePath("runtime", p.Runtime.ID, be)
		if exists(filepath.Join(dst, exeName("llama-server"))) || !exists(filepath.Join(src, exeName("llama-server"))) {
			continue
		}
		tmp := dst + ".installing"
		os.RemoveAll(tmp)
		err := linkTree(src, tmp)
		if err == nil {
			err = os.Rename(tmp, dst)
		}
		if err != nil {
			os.RemoveAll(tmp)
			logf("adopt: could not link runtime %s: %v", be, err)
			continue
		}
		logf("adopt: linked runtime %s/%s from %s", p.Runtime.ID, be, old)
	}
}

func linkTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		return os.Link(p, filepath.Join(dst, rel))
	})
}
