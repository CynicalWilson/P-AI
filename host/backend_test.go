package main

import (
	"slices"
	"testing"
)

func TestServerArgsSWAFull(t *testing.T) {
	t.Setenv("PAI_HOME", t.TempDir())
	p := &Package{Models: []ModelSpec{{Role: "main", File: "m.gguf"}}, Server: defaultServer(ServerConfig{})}
	c := &Choice{Backend: "cuda", Device: &Device{ID: "CUDA0"}}
	if slices.Contains(ServerArgs(p, c, 1, "k"), "--swa-full") {
		t.Fatal("--swa-full must be off by default: it costs about 0.4 GB of graphics memory")
	}
	p.Server.SWAFull = true
	if !slices.Contains(ServerArgs(p, c, 1, "k"), "--swa-full") {
		t.Fatal("swa_full: true must add --swa-full")
	}
}
