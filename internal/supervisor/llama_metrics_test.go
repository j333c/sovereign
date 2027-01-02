package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

type metricsMockEngine struct {
	*MockRuntimeEngine
	memBytes int64
	fdinfo   string
	execCmds [][]string
}

func (m *metricsMockEngine) ContainerMemoryUsage(ctx context.Context, name string) (int64, error) {
	return m.memBytes, nil
}

func (m *metricsMockEngine) ExecInContainer(ctx context.Context, name string, cmd []string) (string, string, error) {
	m.execCmds = append(m.execCmds, cmd)
	return m.fdinfo, "", nil
}

func TestComputeContainerMemoryBytes(t *testing.T) {
	// cgroup v2: usage - inactive_file
	if got := ComputeContainerMemoryBytes(6000, 1000, 500); got != 5000 {
		t.Errorf("cgroup v2: expected 5000, got %d", got)
	}
	// cgroup v1 fallback: usage - cache
	if got := ComputeContainerMemoryBytes(6000, 0, 1500); got != 4500 {
		t.Errorf("cgroup v1: expected 4500, got %d", got)
	}
	// fallback to raw usage if cache > usage
	if got := ComputeContainerMemoryBytes(1000, 2000, 0); got != 1000 {
		t.Errorf("underflow guard: expected 1000, got %d", got)
	}
}

func TestParseDRMFDInfoVRAM(t *testing.T) {
	// Intel xe + dup() fd sharing same drm-client-id + field order where drm-resident appears before drm-client-id
	raw := `pos:	0
drm-driver:	xe
drm-resident-vram0:	14336 MiB
drm-client-id:	42
pos:	0
drm-driver:	xe
drm-client-id:	42
drm-resident-vram0:	14336 MiB
pos:	0
drm-driver:	i915
drm-client-id:	99
drm-resident-local0:	1024 KiB
`
	want := int64(14336)*1024*1024 + int64(1024)*1024
	if got := ParseDRMFDInfoVRAM(raw); got != want {
		t.Errorf("expected %d bytes, got %d", want, got)
	}
}

func TestProbeLlamaRuntimeMetrics_SelectsDGPUAndFallsBackToFDInfo(t *testing.T) {
	tmpRoot := t.TempDir()
	devRoot := filepath.Join(tmpRoot, "dev")
	sysRoot := filepath.Join(tmpRoot, "sys")
	procRoot := filepath.Join(tmpRoot, "proc")
	_ = os.MkdirAll(filepath.Join(devRoot, "dri"), 0755)
	_ = os.MkdirAll(procRoot, 0755)

	// card0 / renderD128 = AMD iGPU with mem_info_vram_used (must NOT be picked!)
	_ = os.WriteFile(filepath.Join(devRoot, "dri", "renderD128"), nil, 0644)
	igpuDir := filepath.Join(sysRoot, "class", "drm", "renderD128", "device")
	_ = os.MkdirAll(igpuDir, 0755)
	_ = os.WriteFile(filepath.Join(igpuDir, "vendor"), []byte("0x1002\n"), 0644)
	_ = os.WriteFile(filepath.Join(igpuDir, "boot_vga"), []byte("1\n"), 0644)
	_ = os.WriteFile(filepath.Join(igpuDir, "mem_info_vram_total"), []byte("2147483648\n"), 0644)
	_ = os.WriteFile(filepath.Join(igpuDir, "mem_info_vram_used"), []byte("748376064\n"), 0644)

	// card1 / renderD129 = Intel Arc dGPU without mem_info_vram_used (must fall back to fdinfo!)
	_ = os.WriteFile(filepath.Join(devRoot, "dri", "renderD129"), nil, 0644)
	dgpuDir := filepath.Join(sysRoot, "class", "drm", "renderD129", "device")
	_ = os.MkdirAll(dgpuDir, 0755)
	_ = os.WriteFile(filepath.Join(dgpuDir, "vendor"), []byte("0x8086\n"), 0644)
	_ = os.WriteFile(filepath.Join(dgpuDir, "boot_vga"), []byte("0\n"), 0644)
	_ = os.WriteFile(filepath.Join(dgpuDir, "mem_info_vram_total"), []byte("17179869184\n"), 0644)

	base := NewMockRuntimeEngine()
	base.containers[ServiceLlama] = &ContainerInfo{Name: ServiceLlama, Running: true}
	eng := &metricsMockEngine{
		MockRuntimeEngine: base,
		memBytes:          5510443008, // ~5.13 GiB
		fdinfo:            "pos:\t0\ndrm-driver:\txe\ndrm-client-id:\t7\ndrm-resident-vram0:\t12288 MiB\n",
	}

	prov := NewLlamaProvisioner(tmpRoot, nil, LlamaProvisionerOptions{
		DevRoot:   devRoot,
		SysfsRoot: sysRoot,
		ProcRoot:  procRoot,
	})

	ram, vram := ProbeLlamaRuntimeMetrics(context.Background(), eng, prov, nil)
	if ram != 5510443008 {
		t.Errorf("expected RAM 5510443008, got %d", ram)
	}
	wantVRAM := int64(12288) * 1024 * 1024
	if vram != wantVRAM {
		t.Errorf("expected dGPU VRAM %d from fdinfo (not iGPU 748376064), got %d", wantVRAM, vram)
	}

	// Stopped container returns (0, 0)
	base.containers[ServiceLlama].Running = false
	ram, vram = ProbeLlamaRuntimeMetrics(context.Background(), eng, prov, nil)
	if ram != 0 || vram != 0 {
		t.Errorf("expected (0, 0) for stopped container, got (%d, %d)", ram, vram)
	}
}

func TestProbeLlamaRuntimeMetrics_AMDSysfsMatchesSelectedNode(t *testing.T) {
	tmpRoot := t.TempDir()
	devRoot := filepath.Join(tmpRoot, "dev")
	sysRoot := filepath.Join(tmpRoot, "sys")
	procRoot := filepath.Join(tmpRoot, "proc")
	_ = os.MkdirAll(filepath.Join(devRoot, "dri"), 0755)
	_ = os.MkdirAll(procRoot, 0755)

	_ = os.WriteFile(filepath.Join(devRoot, "dri", "renderD128"), nil, 0644)
	amdDir := filepath.Join(sysRoot, "class", "drm", "renderD128", "device")
	_ = os.MkdirAll(amdDir, 0755)
	_ = os.WriteFile(filepath.Join(amdDir, "vendor"), []byte("0x1002\n"), 0644)
	_ = os.WriteFile(filepath.Join(amdDir, "mem_info_vram_used"), []byte("4294967296\n"), 0644)

	base := NewMockRuntimeEngine()
	base.containers[ServiceLlama] = &ContainerInfo{Name: ServiceLlama, Running: true}
	eng := &metricsMockEngine{
		MockRuntimeEngine: base,
		memBytes:          2147483648,
	}

	prov := NewLlamaProvisioner(tmpRoot, nil, LlamaProvisionerOptions{
		DevRoot:   devRoot,
		SysfsRoot: sysRoot,
		ProcRoot:  procRoot,
	})

	ram, vram := ProbeLlamaRuntimeMetrics(context.Background(), eng, prov, nil)
	if ram != 2147483648 || vram != 4294967296 {
		t.Errorf("expected (2147483648, 4294967296), got (%d, %d)", ram, vram)
	}
	if len(eng.execCmds) != 0 {
		t.Errorf("expected zero ExecInContainer calls when sysfs provides VRAM, got %d", len(eng.execCmds))
	}
}
