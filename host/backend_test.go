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

func TestMinFreeVRAMPerBackend(t *testing.T) {
	s := defaultServer(ServerConfig{})
	if s.minFree("cuda") != 2500 || s.minFree("vulkan") != 3500 {
		t.Fatalf("got cuda %d, vulkan %d", s.minFree("cuda"), s.minFree("vulkan"))
	}
}

func TestCapNvidiaFree(t *testing.T) {
	const card = "NVIDIA GeForce RTX 4090"
	free := parseNvidiaFree(card + ", 1367\r\nNVIDIA X, 9000\r\nNVIDIA X, 500\r\nbroken, [N/A]\r\n")
	if free[card] != 1367 || free["NVIDIA X"] != 500 || len(free) != 2 {
		t.Fatalf("parsed %v", free)
	}
	devs := []Device{
		{ID: "Vulkan0", Name: "Intel(R) UHD Graphics 770", FreeMiB: 40000},
		{ID: "Vulkan1", Name: card, FreeMiB: 18894},
		{ID: "CUDA0", Name: card, FreeMiB: 20000},
	}
	capNvidiaFree(devs, free)
	if devs[0].FreeMiB != 40000 || devs[1].FreeMiB != 1367 || devs[2].FreeMiB != 1367 {
		t.Fatalf("got %+v", devs)
	}
	capNvidiaFree(devs, nil) // nvidia-smi missing: keep what llama-server says
	capNvidiaFree(devs, map[string]int{card: 5000})
	if devs[1].FreeMiB != 1367 {
		t.Fatal("the free memory must never be raised")
	}
}
