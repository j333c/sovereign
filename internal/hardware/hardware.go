// Package hardware collects appliance telemetry and hardware metrics across CPU, memory,
// storage SMART diagnostics, thermals, and GPU resources.
//
// Invariants & Boundaries:
// - Hardware Sensors: Intel/AMD DRM sysfs, NVML for NVIDIA GPUs, thermal sysfs, and SMART disk telemetry.
// - GPU Idle Surrender: Monitors GPU activity and orchestrates VRAM surrender after 300 seconds of idle.
// - Air-Gapped Operation: Telemetry is computed strictly on-device without external telemetry phoning.
package hardware

import (
	"bufio"
	"context"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// TelemetrySnapshot represents instantaneous hardware performance metrics.
type TelemetrySnapshot struct {
	CPUUsagePercent     float64 `json:"cpu_usage_percent"`
	MemoryUsedBytes     uint64  `json:"memory_used_bytes"`
	MemoryTotalBytes    uint64  `json:"memory_total_bytes"`
	StorageUsedBytes    uint64  `json:"storage_used_bytes"`
	StorageTotalBytes   uint64  `json:"storage_total_bytes"`
	TemperatureCelsius  float64 `json:"temperature_celsius"`
	GPUUsagePercent     float64 `json:"gpu_usage_percent,omitempty"`
	GPUMemoryUsedBytes  uint64  `json:"gpu_memory_used_bytes,omitempty"`
	GPUMemoryTotalBytes uint64  `json:"gpu_memory_total_bytes,omitempty"`
}

// Collector provides telemetry reads for the real-time SSE stream.
type Collector interface {
	CollectSnapshot(ctx context.Context) (*TelemetrySnapshot, error)
}

// SystemCollector reads hardware metrics from host sysfs/procfs with safe fallbacks.
type SystemCollector struct {
	mu             sync.Mutex
	prevCPUTotal   uint64
	prevCPUIdle    uint64
	hasPrevCPU     bool
	lastCPUPercent float64
}

// NewSystemCollector initializes a new SystemCollector instance.
func NewSystemCollector() *SystemCollector {
	return &SystemCollector{}
}

// CollectSnapshot collects CPU, memory, and thermal metrics.
func (c *SystemCollector) CollectSnapshot(ctx context.Context) (*TelemetrySnapshot, error) {
	memUsed, memTotal := c.readMemory()
	cpuPercent := c.readCPUUsage()
	tempC := readTemperatureCelsius()

	return &TelemetrySnapshot{
		CPUUsagePercent:    math.Round(cpuPercent*10) / 10,
		MemoryUsedBytes:    memUsed,
		MemoryTotalBytes:   memTotal,
		TemperatureCelsius: tempC,
	}, nil
}

func readTemperatureCelsius() float64 {
	entries, err := os.ReadDir("/sys/class/thermal")
	if err != nil {
		return 0
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "thermal_zone") {
			continue
		}
		data, err := os.ReadFile("/sys/class/thermal/" + entry.Name() + "/temp")
		if err != nil {
			continue
		}
		raw := strings.TrimSpace(string(data))
		milliC, err := strconv.ParseFloat(raw, 64)
		if err != nil || milliC <= 0 {
			continue
		}
		return math.Round((milliC/1000.0)*10) / 10
	}
	return 0
}

func (c *SystemCollector) readMemory() (uint64, uint64) {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		// Non-linux or container fallback using runtime stats
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.Alloc, ms.Sys
	}
	defer file.Close()

	var memTotalKb, memAvailableKb uint64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			if val, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				memTotalKb = val
			}
		case "MemAvailable:":
			if val, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				memAvailableKb = val
			}
		}
	}

	if memTotalKb > 0 {
		memTotal := memTotalKb * 1024
		var memUsed uint64
		if memTotalKb > memAvailableKb {
			memUsed = (memTotalKb - memAvailableKb) * 1024
		}
		return memUsed, memTotal
	}

	return 0, 0
}

func (c *SystemCollector) readCPUUsage() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()

	file, err := os.Open("/proc/stat")
	if err != nil {
		return 0
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return 0
	}

	fields := strings.Fields(scanner.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0
	}

	var total uint64
	var idle uint64
	for i := 1; i < len(fields); i++ {
		val, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += val
		if i == 4 || i == 5 { // idle is index 4, iowait is index 5
			idle += val
		}
	}

	if !c.hasPrevCPU || total < c.prevCPUTotal || idle < c.prevCPUIdle {
		c.prevCPUTotal = total
		c.prevCPUIdle = idle
		c.hasPrevCPU = true
		c.lastCPUPercent = 0
		return 0
	}

	deltaTotal := total - c.prevCPUTotal
	deltaIdle := idle - c.prevCPUIdle
	c.prevCPUTotal = total
	c.prevCPUIdle = idle

	if deltaTotal == 0 {
		if c.lastCPUPercent > 0 {
			return c.lastCPUPercent
		}
		return 0
	}

	active := deltaTotal
	if deltaTotal > deltaIdle {
		active = deltaTotal - deltaIdle
	} else {
		active = 0
	}

	pct := (float64(active) / float64(deltaTotal)) * 100.0
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	c.lastCPUPercent = pct
	return pct
}

