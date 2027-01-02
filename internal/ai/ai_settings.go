package ai

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// AISettings represents operational AI parameters and hardware footprints.
type AISettings struct {
	ActiveModel        string  `json:"active_model"`
	GPULayers          int     `json:"gpu_layers"`
	ContextLength      int     `json:"context_length"`
	IdleTimeoutSeconds int     `json:"idle_timeout_seconds"`
	FlashAttention     bool    `json:"flash_attention"`
	TokensPerSec       float64 `json:"tokens_per_sec"`
	VRAMUsageBytes     int64   `json:"vram_usage_bytes"`
	RAMUsageBytes      int64   `json:"ram_usage_bytes"`
	HasGPU             bool    `json:"has_gpu"`
	Preset             string  `json:"preset"`
}

// AISettingsUpdate contains mutable AI operational parameters.
type AISettingsUpdate struct {
	GPULayers          *int    `json:"gpu_layers,omitempty"`
	ContextLength      *int    `json:"context_length,omitempty"`
	IdleTimeoutSeconds *int    `json:"idle_timeout_seconds,omitempty"`
	ActiveModel        *string `json:"active_model,omitempty"`
	Preset             *string `json:"preset,omitempty"`
}

// GetSettings retrieves the current AI operational parameters and footprints.
func (m *ModelManager) GetSettings(ctx context.Context) (*AISettings, error) {
	m.mu.RLock()
	store := m.store
	arb := m.arbitrator
	m.mu.RUnlock()

	active := m.ActiveModel(ctx)
	isGPU := false
	idleTimeout := 300

	if arb != nil {
		status := arb.Status()
		isGPU = status.IsGPU
		if status.IdleTimeoutSeconds > 0 {
			idleTimeout = status.IdleTimeoutSeconds
		}
	}

	gpuLayers := 0
	if isGPU {
		gpuLayers = 99
	}
	ctxLength := 8192
	presetID := PresetBalanced.ID

	if store != nil {
		if val, err := store.GetSetting(ctx, "ai_gpu_layers"); err == nil && val != "" {
			if parsed, pErr := strconv.Atoi(val); pErr == nil {
				gpuLayers = parsed
			}
		}
		if val, err := store.GetSetting(ctx, "ai_context_length"); err == nil && val != "" {
			if parsed, pErr := strconv.Atoi(val); pErr == nil {
				ctxLength = parsed
			}
		}
		if val, err := store.GetSetting(ctx, "ai_idle_timeout_seconds"); err == nil && val != "" {
			if parsed, pErr := strconv.Atoi(val); pErr == nil {
				idleTimeout = parsed
			}
		}
		if val, err := store.GetSetting(ctx, "ai_preset"); err == nil && val != "" {
			if p, ok := GetPreset(val); ok {
				presetID = p.ID
			}
		}
	} else {
		m.mu.RLock()
		if val := m.memSettings["ai_gpu_layers"]; val != "" {
			if parsed, pErr := strconv.Atoi(val); pErr == nil {
				gpuLayers = parsed
			}
		}
		if val := m.memSettings["ai_context_length"]; val != "" {
			if parsed, pErr := strconv.Atoi(val); pErr == nil {
				ctxLength = parsed
			}
		}
		if val := m.memSettings["ai_idle_timeout_seconds"]; val != "" {
			if parsed, pErr := strconv.Atoi(val); pErr == nil {
				idleTimeout = parsed
			}
		}
		if val := m.memSettings["ai_preset"]; val != "" {
			if p, ok := GetPreset(val); ok {
				presetID = p.ID
			}
		}
		m.mu.RUnlock()
	}

	ramBytes, vramBytes := m.runtimeStats(ctx)
	tps := m.modelSpeed(active, true)

	return &AISettings{
		ActiveModel:        active,
		GPULayers:          gpuLayers,
		ContextLength:      ctxLength,
		IdleTimeoutSeconds: idleTimeout,
		FlashAttention:     true,
		TokensPerSec:       tps,
		VRAMUsageBytes:     vramBytes,
		RAMUsageBytes:      ramBytes,
		HasGPU:             isGPU,
		Preset:             presetID,
	}, nil
}

// UpdateSettings updates AI operational parameters, persisting them to store and applying
// them immediately to runtime components.
func (m *ModelManager) UpdateSettings(ctx context.Context, update AISettingsUpdate) (*AISettings, error) {
	m.mu.RLock()
	store := m.store
	arb := m.arbitrator
	reloader := m.reloader
	m.mu.RUnlock()

	if update.GPULayers != nil {
		if *update.GPULayers < 0 || *update.GPULayers > 100 {
			return nil, errors.New("gpu_layers must be between 0 and 100")
		}
		val := strconv.Itoa(*update.GPULayers)
		if store != nil {
			_ = store.SetSetting(ctx, "ai_gpu_layers", val)
		} else {
			m.mu.Lock()
			m.memSettings["ai_gpu_layers"] = val
			m.mu.Unlock()
		}
	}

	if update.ContextLength != nil {
		if *update.ContextLength <= 0 || *update.ContextLength > 131072 {
			return nil, errors.New("context_length must be positive and <= 131072")
		}
		val := strconv.Itoa(*update.ContextLength)
		if store != nil {
			_ = store.SetSetting(ctx, "ai_context_length", val)
		} else {
			m.mu.Lock()
			m.memSettings["ai_context_length"] = val
			m.mu.Unlock()
		}
	}

	if update.IdleTimeoutSeconds != nil {
		if *update.IdleTimeoutSeconds < 60 || *update.IdleTimeoutSeconds > 3600 {
			return nil, errors.New("idle_timeout_seconds must be between 60 and 3600")
		}
		val := strconv.Itoa(*update.IdleTimeoutSeconds)
		if store != nil {
			_ = store.SetSetting(ctx, "ai_idle_timeout_seconds", val)
		} else {
			m.mu.Lock()
			m.memSettings["ai_idle_timeout_seconds"] = val
			m.mu.Unlock()
		}
		if arb != nil {
			arb.SetIdleTimeout(time.Duration(*update.IdleTimeoutSeconds) * time.Second)
		}
	}

	if update.Preset != nil {
		preset, ok := GetPreset(*update.Preset)
		if !ok {
			return nil, fmt.Errorf("unknown preset %q: must be one of precise, balanced, creative", *update.Preset)
		}
		if store != nil {
			_ = store.SetSetting(ctx, "ai_preset", preset.ID)
		} else {
			m.mu.Lock()
			m.memSettings["ai_preset"] = preset.ID
			m.mu.Unlock()
		}
	}

	if update.ActiveModel != nil && *update.ActiveModel != "" {
		if err := m.SetActiveModel(ctx, *update.ActiveModel); err != nil {
			return nil, err
		}
	} else if update.GPULayers != nil || update.ContextLength != nil {
		// Parameter changes take effect on reload. Detach from the caller's request
		// context so client disconnects/timeouts cannot abort a multi-second model reload.
		if reloader != nil {
			reloadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
			defer cancel()
			if err := reloader.ReloadService(reloadCtx, "llama"); err != nil {
				m.logger.Warn("failed to reload llama service after AI settings update", "error", err)
			}
		}
	}

	m.logRecorder.Add(
		time.Now().UTC(),
		"INFO",
		"ai-settings",
		"Updated AI operational parameters (gpu_layers, context_length, idle_timeout)",
	)

	return m.GetSettings(ctx)
}

// ReloadAIEngine triggers a graceful reload of the AI inference engine container.
func (m *ModelManager) ReloadAIEngine(ctx context.Context) error {
	m.mu.RLock()
	reloader := m.reloader
	arb := m.arbitrator
	m.mu.RUnlock()

	if reloader != nil {
		if err := reloader.ReloadService(ctx, "llama"); err != nil {
			return fmt.Errorf("failed to reload llama service: %w", err)
		}
	}

	if arb != nil {
		arb.SetState(ArbitratorStateReady)
		arb.RecordActivity()
	}

	m.logRecorder.Add(
		time.Now().UTC(),
		"INFO",
		"ai-engine",
		"Administrative reload of AI inference backend engine completed successfully",
	)

	m.logger.Info("reloaded AI inference engine backend")
	return nil
}
