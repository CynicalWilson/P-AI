package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Device is one GPU as reported by `llama-server --list-devices`.
type Device struct {
	ID       string // e.g. CUDA0, Vulkan1
	Name     string
	TotalMiB int
	FreeMiB  int
}

// Choice is the backend the host will run on.
type Choice struct {
	Backend string // cuda | vulkan | cpu
	Dir     string // runtime directory holding llama-server
	Device  *Device
	Reason  string
}

var devLine = regexp.MustCompile(`^\s*([A-Za-z]+\d+):\s*(.+?)\s*\((\d+) MiB,\s*(\d+) MiB free\)`)

// integrated GPUs report shared system RAM as "free" VRAM; they are slower than the CPU path for this model.
var integrated = regexp.MustCompile(`(?i)(UHD Graphics|Iris|Intel\(R\) Graphics|Intel\(R\) Arc\(TM\) Graphics|Radeon\(TM\) Graphics|Radeon Graphics|Microsoft Basic|llvmpipe|SwiftShader)`)

func listDevices(serverExe string) ([]Device, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, serverExe, "--list-devices")
	cmd.Dir = filepath.Dir(serverExe)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return nil, err
	}
	var devs []Device
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		m := devLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		t, _ := strconv.Atoi(m[3])
		f, _ := strconv.Atoi(m[4])
		devs = append(devs, Device{ID: m[1], Name: m[2], TotalMiB: t, FreeMiB: f})
	}
	for _, d := range devs {
		if isNvidiaVulkan(d) {
			capVulkanFree(devs, nvidiaFree())
			break
		}
	}
	return devs, nil
}

func isNvidiaVulkan(d Device) bool {
	return strings.HasPrefix(d.ID, "Vulkan") && strings.Contains(strings.ToLower(d.Name), "nvidia")
}

// capVulkanFree lowers the free memory of NVIDIA cards listed by Vulkan to what the driver reports. On Windows,
// Vulkan does not count memory held by other programs: it showed 18.9 GB free on a card with 1.4 GB left.
func capVulkanFree(devs []Device, free map[string]int) {
	for i := range devs {
		if f, ok := free[devs[i].Name]; ok && isNvidiaVulkan(devs[i]) && f < devs[i].FreeMiB {
			devs[i].FreeMiB = f
		}
	}
}

// nvidiaFree asks nvidia-smi, which comes with the NVIDIA driver, for the free MiB per card name. It returns nil if
// that fails; the Vulkan figure is used then.
func nvidiaFree() map[string]int {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "nvidia-smi.exe")
	if runtime.GOOS != "windows" || !exists(exe) {
		exe = "nvidia-smi"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--query-gpu=name,memory.free", "--format=csv,noheader,nounits")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseNvidiaFree(string(out))
}

// parseNvidiaFree reads "name, MiB" lines. Of several cards with the same name it keeps the fullest one, because
// the name does not tell which of them a Vulkan device is.
func parseNvidiaFree(out string) map[string]int {
	free := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		i := strings.LastIndex(line, ",")
		if i < 0 {
			continue
		}
		name := strings.TrimSpace(line[:i])
		f, err := strconv.Atoi(strings.TrimSpace(line[i+1:]))
		if err != nil {
			continue
		}
		if old, ok := free[name]; !ok || f < old {
			free[name] = f
		}
	}
	return free
}

// ChooseBackend picks CUDA, then Vulkan, then CPU: the first GPU backend that has a discrete GPU
// with at least MinFreeVRAMMiB free wins. PAI_BACKEND forces one.
// skip holds backends that already failed to start in this host's lifetime (CUDA failing falls back to Vulkan).
func ChooseBackend(p *Package, skip map[string]bool) (*Choice, []string, error) {
	return chooseIn(p, homePath("runtime", p.Runtime.ID), skip)
}

// chooseIn is ChooseBackend for a runtime folder anywhere (the store, or a bundle for 'doctor --bundle').
func chooseIn(p *Package, rt string, skip map[string]bool) (*Choice, []string, error) {
	force := strings.ToLower(os.Getenv("PAI_BACKEND"))
	var notes []string
	have := map[string]bool{}
	for _, b := range p.Runtime.Backends {
		if exists(filepath.Join(rt, b, exeName("llama-server"))) {
			have[b] = true
		}
	}
	if len(have) == 0 {
		return nil, nil, fmt.Errorf("no runtime installed under %s", rt)
	}
	for _, b := range []string{"cuda", "vulkan"} {
		if !have[b] || (force != "" && force != "auto" && force != b) {
			continue
		}
		if skip[b] {
			notes = append(notes, b+": failed to start earlier, skipped")
			continue
		}
		exe := filepath.Join(rt, b, exeName("llama-server"))
		devs, err := listDevices(exe)
		if err != nil {
			notes = append(notes, fmt.Sprintf("%s: %v", b, err))
			continue
		}
		var best *Device
		for i := range devs {
			d := &devs[i]
			if integrated.MatchString(d.Name) {
				notes = append(notes, fmt.Sprintf("%s: skip integrated %s", b, d.Name))
				continue
			}
			if best == nil || d.FreeMiB > best.FreeMiB {
				best = d
			}
		}
		if best == nil {
			notes = append(notes, b+": no discrete GPU")
			continue
		}
		if need := p.Server.minFree(b); best.FreeMiB < need && force != b {
			notes = append(notes, fmt.Sprintf("%s: %s has %d MiB free, need %d", b, best.Name, best.FreeMiB, need))
			continue
		}
		return &Choice{Backend: b, Dir: filepath.Dir(exe), Device: best,
			Reason: fmt.Sprintf("%s with %d MiB free", best.Name, best.FreeMiB)}, notes, nil
	}
	if !have["cpu"] {
		return nil, notes, fmt.Errorf("no usable GPU and no CPU runtime installed")
	}
	return &Choice{Backend: "cpu", Dir: filepath.Join(rt, "cpu"), Reason: "no suitable GPU"}, notes, nil
}

// cpuThreads: decode is memory-bandwidth bound, so more than ~8 threads does not help and starves the app.
func cpuThreads(p *Package) int {
	if p.Server.CPUThreads > 0 {
		return p.Server.CPUThreads
	}
	n := runtime.NumCPU() / 2
	if n > 8 {
		n = 8
	}
	if n < 2 {
		n = 2
	}
	return n
}

// ServerArgs builds the llama-server command line for the chosen backend.
func ServerArgs(p *Package, c *Choice, port int, keyFile string) []string {
	main := p.model("main")
	s := p.Server
	args := []string{
		"-m", homePath("models", main.File),
		"--alias", s.Alias,
		"--host", "127.0.0.1", "--port", strconv.Itoa(port),
		"--api-key-file", keyFile,
		"-c", strconv.Itoa(s.Ctx), "-np", strconv.Itoa(s.Parallel), "--kv-unified",
		"--jinja", "--reasoning-budget", "0",
		"-fa", "on", "--ctx-checkpoints", "64", "--checkpoint-min-step", "16",
		"--fit", "off", "--no-webui",
	}
	if s.SWAFull {
		args = append(args, "--swa-full")
	}
	if s.SleepIdleSeconds > 0 {
		args = append(args, "--sleep-idle-seconds", strconv.Itoa(s.SleepIdleSeconds))
	}
	draft := p.model("draft")
	useDraft := draft != nil && exists(homePath("models", draft.File)) && (c.Backend != "cpu" || !s.NoDraftOnCPU)
	if c.Backend == "cpu" {
		args = append(args, "-ngl", "0", "-t", strconv.Itoa(cpuThreads(p)))
	} else {
		args = append(args, "-ngl", "99", "-dev", c.Device.ID)
	}
	if useDraft {
		args = append(args, "--spec-type", "draft-mtp", "--spec-draft-model", homePath("models", draft.File),
			"--spec-draft-n-max", strconv.Itoa(s.DraftNMax))
		if c.Backend != "cpu" {
			args = append(args, "-devd", c.Device.ID)
		}
	}
	return append(args, s.ExtraArgs...)
}

func usesDraft(args []string) bool {
	for _, a := range args {
		if a == "--spec-draft-model" {
			return true
		}
	}
	return false
}
