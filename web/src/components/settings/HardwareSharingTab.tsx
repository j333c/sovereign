"use client";

import React, { useState, useEffect } from "react";
import { DashboardTranslations } from "@/lib/i18n";
import type { SystemHardwareReport } from "@/lib/api";
import { formatBytes } from "@/lib/format";

export interface HardwareSharingTabProps {
  t: DashboardTranslations;
  hardware?: SystemHardwareReport | null;
  gpuJellyfinDevice?: string;
  gpuLlamaDevice?: string;
  gpuTranscodeDevice?: string;
  onSaveGPUAssignments?: (assignments: {
    gpu_jellyfin_device: string;
    gpu_llama_device: string;
    gpu_transcode_device: string;
  }) => Promise<void> | void;
}

export function HardwareSharingTab({
  t,
  hardware,
  gpuJellyfinDevice = "",
  gpuLlamaDevice = "",
  gpuTranscodeDevice = "",
  onSaveGPUAssignments,
}: HardwareSharingTabProps) {
  const [jellyfinDev, setJellyfinDev] = useState(gpuJellyfinDevice);
  const [llamaDev, setLlamaDev] = useState(gpuLlamaDevice);
  const [transcodeDev, setTranscodeDev] = useState(gpuTranscodeDevice);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<{ kind: "success" | "error"; message: string } | null>(null);

  useEffect(() => {
    setJellyfinDev(gpuJellyfinDevice);
    setLlamaDev(gpuLlamaDevice);
    setTranscodeDev(gpuTranscodeDevice);
  }, [gpuJellyfinDevice, gpuLlamaDevice, gpuTranscodeDevice]);

  const gpus = hardware?.gpus ?? [];
  const modeLabel =
    hardware?.gpu_mode === "hybrid"
      ? t.gpuModeHybrid
      : hardware?.gpu_mode === "single"
      ? t.gpuModeSingle
      : t.gpuModeCpu;

  const roleLabel = (role: string) => {
    if (role === "igpu") return t.gpuRoleIGPU;
    if (role === "dgpu") return t.gpuRoleDGPU;
    return t.gpuRolePrimary;
  };

  async function handleSave() {
    if (!onSaveGPUAssignments) return;
    setSaving(true);
    setFeedback(null);
    try {
      await onSaveGPUAssignments({
        gpu_jellyfin_device: jellyfinDev,
        gpu_llama_device: llamaDev,
        gpu_transcode_device: transcodeDev,
      });
      setFeedback({ kind: "success", message: t.gpuSavedSuccess });
    } catch {
      setFeedback({ kind: "error", message: t.gpuSaveFailed });
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="flex flex-col gap-6" data-testid="gpu-settings-panel">
      {/* Detected GPUs & Mode */}
      <section className="rounded-xl border border-[#E5E7EB] bg-white p-6 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-[#F1F5F9]">
          <div>
            <h1 className="text-lg font-semibold text-[#0F172A]">{t.gpuSharing}</h1>
            <p className="mt-1 text-xs text-[#64748B]">{t.balanceHardwareSharing}</p>
          </div>
          {hardware && (
            <span
              className="inline-flex items-center rounded-full border border-blue-200 bg-blue-50 px-3 py-1 text-xs font-semibold text-blue-800"
              data-testid="gpu-mode-badge"
            >
              {t.gpuModeLabel}: {modeLabel}
            </span>
          )}
        </div>

        {/* Discovered GPU Cards */}
        <div className="mt-4">
          <h2 className="text-sm font-semibold text-[#0F172A]">{t.detectedGpusLabel}</h2>
          {gpus.length === 0 ? (
            <p className="mt-2 text-xs text-[#64748B]">{t.gpuModeCpu}</p>
          ) : (
            <div className="mt-3 grid grid-cols-1 md:grid-cols-2 gap-3" data-testid="detected-gpus-list">
              {gpus.map((gpu) => (
                <div
                  key={gpu.path}
                  className="rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] p-4 text-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold text-sm text-[#0F172A]">
                      {gpu.vendor_name} · {gpu.name}
                    </span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                        gpu.role === "dgpu"
                          ? "bg-indigo-100 text-indigo-800"
                          : "bg-emerald-100 text-emerald-800"
                      }`}
                    >
                      {roleLabel(gpu.role)}
                    </span>
                  </div>
                  <div className="mt-2 space-y-1 text-[#475569]">
                    <div className="font-mono">{gpu.path}</div>
                    {gpu.pci_address && <div>PCI: <span className="font-mono">{gpu.pci_address}</span></div>}
                    <div>
                      Accel: <span className="font-semibold uppercase text-[#0F172A]">{gpu.accel_type}</span>
                      {gpu.vram_bytes && gpu.vram_bytes > 0 ? ` · VRAM: ${formatBytes(gpu.vram_bytes)}` : ""}
                    </div>
                    {gpu.assigned_to && gpu.assigned_to.length > 0 && (
                      <div className="pt-1 flex flex-wrap gap-1.5">
                        {gpu.assigned_to.map((svc) => (
                          <span
                            key={svc}
                            className="rounded bg-white border border-[#CBD5E1] px-2 py-0.5 text-[11px] font-medium text-[#334155]"
                          >
                            {svc}
                          </span>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Interactive GPU Workload Assignments */}
        {gpus.length > 0 && onSaveGPUAssignments && (
          <div className="mt-6 pt-5 border-t border-[#F1F5F9]">
            <h2 className="text-sm font-semibold text-[#0F172A]">{t.gpuAssignmentsTitle}</h2>
            <p className="mt-1 text-xs text-[#64748B]">{t.gpuRestartHint}</p>

            <div className="mt-4 grid grid-cols-1 sm:grid-cols-3 gap-4 text-xs">
              <div>
                <label htmlFor="gpu-jellyfin-select" className="block font-medium text-[#334155] mb-1">
                  {t.gpuAssignJellyfin}
                </label>
                <select
                  id="gpu-jellyfin-select"
                  value={jellyfinDev}
                  onChange={(e) => setJellyfinDev(e.target.value)}
                  className="w-full min-h-[44px] rounded-lg border border-[#CBD5E1] bg-white px-3 py-2 text-xs font-medium text-[#0F172A] focus:outline-none focus:ring-2 focus:ring-blue-600 cursor-pointer"
                  data-testid="gpu-jellyfin-select"
                >
                  <option value="">{t.gpuAutoDetect}</option>
                  {gpus.map((g) => (
                    <option key={g.path} value={g.path}>
                      {g.vendor_name} {g.name} ({roleLabel(g.role)} · {g.accel_type.toUpperCase()})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label htmlFor="gpu-llama-select" className="block font-medium text-[#334155] mb-1">
                  {t.gpuAssignLlama}
                </label>
                <select
                  id="gpu-llama-select"
                  value={llamaDev}
                  onChange={(e) => setLlamaDev(e.target.value)}
                  className="w-full min-h-[44px] rounded-lg border border-[#CBD5E1] bg-white px-3 py-2 text-xs font-medium text-[#0F172A] focus:outline-none focus:ring-2 focus:ring-blue-600 cursor-pointer"
                  data-testid="gpu-llama-select"
                >
                  <option value="">{t.gpuAutoDetect}</option>
                  {gpus.map((g) => (
                    <option key={g.path} value={g.path}>
                      {g.vendor_name} {g.name} ({roleLabel(g.role)} · {g.accel_type.toUpperCase()})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label htmlFor="gpu-transcode-select" className="block font-medium text-[#334155] mb-1">
                  {t.gpuAssignTranscode}
                </label>
                <select
                  id="gpu-transcode-select"
                  value={transcodeDev}
                  onChange={(e) => setTranscodeDev(e.target.value)}
                  className="w-full min-h-[44px] rounded-lg border border-[#CBD5E1] bg-white px-3 py-2 text-xs font-medium text-[#0F172A] focus:outline-none focus:ring-2 focus:ring-blue-600 cursor-pointer"
                  data-testid="gpu-transcode-select"
                >
                  <option value="">{t.gpuAutoDetect}</option>
                  {gpus.map((g) => (
                    <option key={g.path} value={g.path}>
                      {g.vendor_name} {g.name} ({roleLabel(g.role)} · {g.accel_type.toUpperCase()})
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {feedback && (
              <div
                role="status"
                className={`mt-4 rounded-lg border p-3 text-xs ${
                  feedback.kind === "success"
                    ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                    : "border-rose-200 bg-rose-50 text-rose-800"
                }`}
                data-testid="gpu-save-feedback"
              >
                {feedback.message}
              </div>
            )}

            <div className="mt-4">
              <button
                type="button"
                onClick={() => void handleSave()}
                disabled={saving}
                className="min-h-[44px] rounded-xl bg-blue-600 px-5 py-2.5 text-xs font-semibold text-white hover:bg-blue-700 transition-colors cursor-pointer disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-600"
                data-testid="gpu-save-btn"
              >
                {saving ? t.saving : t.saveChanges}
              </button>
            </div>
          </div>
        )}

        {/* Daytime / Nighttime Schedule Bar */}
        <div className="mt-6 rounded-lg border border-[#E5E7EB] bg-[#F8F9FA] p-4">
          <div className="flex justify-between text-xs font-semibold text-[#0F172A]">
            <span>{t.daytimeSchedule}</span>
            <span>{t.nighttimeSchedule}</span>
          </div>

          <div className="mt-3 flex h-8 overflow-hidden rounded-md text-xs font-bold text-white">
            <div className="flex items-center justify-center bg-blue-600 w-3/4">
              {t.interactiveAILabel}
            </div>
            <div className="flex items-center justify-center bg-[#0F172A] w-1/4">
              {t.batchTranscodeLabel}
            </div>
          </div>

          <div className="mt-2 flex justify-between text-[11px] text-[#64748B]">
            <span>00:00</span>
            <span>06:00</span>
            <span>12:00</span>
            <span>18:00</span>
            <span>24:00</span>
          </div>
        </div>
      </section>
    </div>
  );
}
