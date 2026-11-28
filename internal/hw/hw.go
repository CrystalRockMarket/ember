// Package hw assesses this machine and recommends a local Ollama model
// that can act as Ember's offline fallback.
package hw

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type GPU struct {
	Name   string
	VRAM   uint64 // bytes, 0 if unknown
	Vendor string
}

type Info struct {
	Arch     string
	Cores    int
	CPUModel string
	AVX2     bool
	RAM      uint64
	AvailRAM uint64
	FreeDisk uint64 // on /var/lib (where Ollama stores models)
	GPUs     []GPU
	Virtual  string
}

type Rec struct {
	Model        string
	Embed        string
	Tier         string
	Why          string
	Expect       string
	Alternatives []string
}

func Assess() Info {
	in := Info{Arch: runtime.GOARCH, Cores: runtime.NumCPU()}
	if f, err := os.Open("/proc/cpuinfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			l := sc.Text()
			if strings.HasPrefix(l, "model name") && in.CPUModel == "" {
				if _, v, ok := strings.Cut(l, ":"); ok {
					in.CPUModel = strings.TrimSpace(v)
				}
			}
			if strings.HasPrefix(l, "flags") && strings.Contains(l, " avx2") {
				in.AVX2 = true
			}
		}
		f.Close()
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var k string
			var v uint64
			fmt.Sscan(sc.Text(), &k, &v)
			if k == "MemTotal:" {
				in.RAM = v * 1024
			}
			if k == "MemAvailable:" {
				in.AvailRAM = v * 1024
			}
		}
		f.Close()
	}
	var st syscall.Statfs_t
	for _, p := range []string{"/usr/share/ollama", "/var/lib", "/"} {
		if syscall.Statfs(p, &st) == nil {
			in.FreeDisk = st.Bavail * uint64(st.Bsize)
			break
		}
	}
	if out, err := exec.Command("nvidia-smi", "--query-gpu=name,memory.total", "--format=csv,noheader,nounits").Output(); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			name, mem, _ := strings.Cut(l, ",")
			mb, _ := strconv.ParseUint(strings.TrimSpace(mem), 10, 64)
			in.GPUs = append(in.GPUs, GPU{Name: strings.TrimSpace(name), VRAM: mb << 20, Vendor: "nvidia"})
		}
	}
	if len(in.GPUs) == 0 {
		if b, err := os.ReadFile("/sys/class/drm/card0/device/mem_info_vram_total"); err == nil {
			v, _ := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
			in.GPUs = append(in.GPUs, GPU{Name: "AMD GPU", VRAM: v, Vendor: "amd"})
		}
	}
	if out, err := exec.Command("systemd-detect-virt").Output(); err == nil {
		in.Virtual = strings.TrimSpace(string(out))
	}
	return in
}

const gib = 1 << 30

// Recommend picks a model by the memory it can actually use. These are
// Ollama library tags; check https://ollama.com/library for newer ones.
func Recommend(in Info) Rec {
	vram := uint64(0)
	for _, g := range in.GPUs {
		if g.VRAM > vram {
			vram = g.VRAM
		}
	}
	// Leave room for the OS and the services this server exists to run.
	budget := in.RAM / 2
	if vram > 0 {
		budget = vram * 9 / 10
	}
	r := Rec{Embed: "nomic-embed-text"}
	switch {
	case budget >= 20*gib:
		r.Model, r.Tier = "qwen3:32b", "large"
		r.Expect = "Strong troubleshooting and planning; close to cloud quality for routine admin work."
		r.Alternatives = []string{"qwen3:14b (faster)", "gemma3:27b"}
	case budget >= 10*gib:
		r.Model, r.Tier = "qwen3:14b", "medium"
		r.Expect = "Good at reading logs, explaining errors and suggesting fixes. Use the cloud model for hard calls."
		r.Alternatives = []string{"qwen3:8b (faster)", "gemma3:12b"}
	case budget >= 5*gib:
		r.Model, r.Tier = "qwen3:8b", "small"
		r.Expect = "Handles summaries, log triage and simple fixes. Leave risky decisions to the cloud model or to you."
		r.Alternatives = []string{"llama3.1:8b", "qwen3:4b (lighter)"}
	case budget >= 2*gib+gib/2:
		r.Model, r.Tier = "qwen3:4b", "tiny"
		r.Expect = "Fine for summarising events and the nightly report. Not reliable for complex diagnosis."
		r.Alternatives = []string{"llama3.2:3b", "gemma3:4b"}
	case budget >= gib:
		r.Model, r.Tier = "qwen3:1.7b", "minimal"
		r.Expect = "Only for short summaries when the cloud is unreachable. Ember will keep decisions rule-based."
		r.Alternatives = []string{"llama3.2:1b", "qwen3:0.6b"}
	default:
		r.Model, r.Tier = "", "none"
		r.Expect = "This machine is too small to run a useful local model alongside its workload. Use the DeepSeek API; Ember's rule-based monitoring still works offline."
		r.Embed = ""
	}
	if vram > 0 {
		r.Why = fmt.Sprintf("GPU with %.0f GiB VRAM — sized to fit in ~90%% of it.", float64(vram)/gib)
	} else {
		r.Why = fmt.Sprintf("No usable GPU, %.1f GiB RAM — sized to use at most half of RAM so your services keep running.", float64(in.RAM)/gib)
		if !in.AVX2 && in.Arch == "amd64" && r.Model != "" {
			r.Expect += " This CPU lacks AVX2, so expect slow responses."
		}
	}
	if in.FreeDisk < 12*gib && r.Model != "" {
		r.Expect += fmt.Sprintf(" Only %.0f GiB free disk — models take 1–20 GiB.", float64(in.FreeDisk)/gib)
	}
	return r
}
