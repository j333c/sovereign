"use client";

import React from "react";
import Link from "next/link";
import { DashboardTranslations } from "@/lib/i18n";
import { DestructiveActionType } from "@/components/DestructiveModal";
import type { ServiceStatus } from "@/lib/api";
import type { StatusLevel } from "@/components/StatusBadge";
import { SERVICE_ID_MAP, mapServiceStatus } from "@/lib/service-status";

export interface ServicesSettingsTabProps {
  t: DashboardTranslations;
  services?: ServiceStatus[];
  busyServiceId?: string | null;
  errorMessage?: string | null;
  onActivateService?: (serviceId: string) => Promise<void> | void;
  onRestartService?: (serviceId: string) => Promise<void> | void;
  onToggleAutoStart?: (serviceId: string, enabled: boolean) => Promise<void> | void;
  onSelectRollbackTarget: (target: { id: string; name: string; icon: string }) => void;
  onOpenDestructiveModal: (state: {
    isOpen: boolean;
    actionType: DestructiveActionType;
    serviceId?: string;
    serviceName?: string;
  }) => void;
}

const STATUS_RANK: Partial<Record<StatusLevel, number>> = {
  error: 5,
  degraded: 4,
  starting: 3,
  healthy: 2,
  stopped: 1,
};

export function resolveServiceRowStatus(
  rowId: string,
  services?: ServiceStatus[]
): StatusLevel | null {
  if (!services || services.length === 0) return null;
  let worst: StatusLevel | null = null;
  for (const svc of services) {
    if (SERVICE_ID_MAP[svc.id] !== rowId) continue;
    const mapped = mapServiceStatus(svc.status, svc.health);
    if (!worst || (STATUS_RANK[mapped] || 0) > (STATUS_RANK[worst] || 0)) {
      worst = mapped;
    }
  }
  return worst;
}

function resolveServiceRowMeta(
  rowId: string,
  services?: ServiceStatus[]
): { imageDownloaded: boolean; autoStart: boolean; reassuranceMessage?: string } {
  const members = (services || []).filter((svc) => SERVICE_ID_MAP[svc.id] === rowId);
  if (members.length === 0) {
    return { imageDownloaded: false, autoStart: false };
  }
  const msg = members.find((svc) => Boolean(svc.reassurance_message))?.reassurance_message;
  return {
    imageDownloaded: members.every((svc) => Boolean(svc.image_downloaded)),
    autoStart: members.some((svc) => Boolean(svc.auto_start)),
    reassuranceMessage: msg,
  };
}

function renderStatusBadge(rowId: string, status: StatusLevel | null, t: DashboardTranslations) {
  if (!status) {
    return (
      <span
        className="text-xs font-semibold text-slate-500"
        data-testid={`service-status-${rowId}`}
        data-status="unknown"
      >
        —
      </span>
    );
  }
  if (status === "healthy") {
    return (
      <span
        className="text-xs font-semibold text-emerald-600"
        data-testid={`service-status-${rowId}`}
        data-status="healthy"
      >
        ● {t.runningHealthy}
      </span>
    );
  }
  if (status === "degraded") {
    return (
      <span
        className="text-xs font-semibold text-amber-600"
        data-testid={`service-status-${rowId}`}
        data-status="degraded"
      >
        ◆ {t.serviceStatusDegraded}
      </span>
    );
  }
  if (status === "starting") {
    return (
      <span
        className="text-xs font-semibold text-blue-600"
        data-testid={`service-status-${rowId}`}
        data-status="starting"
      >
        ◌ {t.serviceStatusStarting}
      </span>
    );
  }
  if (status === "stopped") {
    return (
      <span
        className="text-xs font-semibold text-slate-600"
        data-testid={`service-status-${rowId}`}
        data-status="stopped"
      >
        ■ {t.serviceStatusStopped}
      </span>
    );
  }
  return (
    <span
      className="text-xs font-semibold text-rose-600"
      data-testid={`service-status-${rowId}`}
      data-status="error"
    >
      ▲ {t.serviceStatusError}
    </span>
  );
}

interface RowConfig {
  id: string;
  icon: string;
  title: string;
  subtitle: string;
  desc: string;
}

export function ServicesSettingsTab({
  t,
  services = [],
  busyServiceId = null,
  errorMessage = null,
  onActivateService,
  onRestartService,
  onToggleAutoStart,
  onSelectRollbackTarget,
  onOpenDestructiveModal,
}: ServicesSettingsTabProps) {
  const rows: RowConfig[] = [
    { id: "video", icon: "🎬", title: t.videoTitle, subtitle: t.videoSubtitle, desc: t.videoDesc },
    { id: "audio", icon: "🎵", title: t.audioTitle, subtitle: t.audioSubtitle, desc: t.audioDesc },
    { id: "dms", icon: "📑", title: t.dmsTitle, subtitle: t.dmsSubtitle, desc: t.dmsDesc },
    { id: "ai", icon: "⚡", title: t.aiTitle, subtitle: t.aiSubtitle, desc: t.aiDesc },
    { id: "optical", icon: "💿", title: t.opticalTitle, subtitle: t.opticalSubtitle, desc: t.opticalDesc },
  ];

  return (
    <section className="rounded-xl border border-[#E5E7EB] bg-white p-6 shadow-xs">
      <h1 className="text-lg font-semibold text-[#0F172A]">{t.tabServices}</h1>
      <p className="mt-1 text-xs text-[#64748B]">{t.servicesTabDesc}</p>

      {errorMessage && (
        <div
          role="alert"
          className="mt-4 rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-800"
          data-testid="services-settings-error"
        >
          {errorMessage}
        </div>
      )}

      <div className="mt-6 divide-y divide-[#F1F5F9]">
        {rows.map((row) => {
          const status = resolveServiceRowStatus(row.id, services);
          const { imageDownloaded, autoStart, reassuranceMessage } = resolveServiceRowMeta(row.id, services);
          const isBusy = busyServiceId === row.id || status === "starting";
          const isRunning = status === "healthy" || status === "degraded";
          const isStoppedOrMissing = !status || status === "stopped" || status === "error";
          const hasInactiveMember = services.some(
            (svc) => SERVICE_ID_MAP[svc.id] === row.id && (svc.status === "inactive" || svc.status === "stopped")
          );
          const needsCompanionInstall = !isStoppedOrMissing && hasInactiveMember;
          const isLlamaMissingModel =
            row.id === "ai" &&
            !imageDownloaded &&
            (Boolean(reassuranceMessage?.toLowerCase().includes("model")) || status === "degraded");

          return (
            <div key={row.id} className="py-4 flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-medium text-[#0F172A]">
                    {row.title} ({row.subtitle})
                  </span>
                  {services.length > 0 && (
                    <span
                      className={`inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ${
                        imageDownloaded
                          ? "bg-slate-100 text-slate-700"
                          : "bg-blue-50 text-blue-700 border border-blue-200"
                      }`}
                      data-testid={`service-install-badge-${row.id}`}
                    >
                      {imageDownloaded ? t.installed : t.notInstalled}
                    </span>
                  )}
                </div>
                <p className="text-xs text-[#64748B] mt-0.5">{row.desc}</p>
                {(reassuranceMessage || isLlamaMissingModel) && (
                  <div
                    className="mt-1.5 rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-xs text-amber-900 flex flex-wrap items-center gap-2"
                    data-testid={`service-hint-${row.id}`}
                  >
                    <span>{isLlamaMissingModel ? t.llamaNeedsModelHint : reassuranceMessage}</span>
                    {row.id === "ai" && (
                      <Link
                        href="/settings?tab=ai"
                        className="font-semibold text-blue-700 underline hover:text-blue-900"
                      >
                        {t.openAISettings} →
                      </Link>
                    )}
                  </div>
                )}
                {isBusy && (
                  <div className="mt-1.5 max-w-sm" role="status">
                    <p className="text-xs text-blue-700">
                      {imageDownloaded ? t.startingMayTakeMinutes : t.pullingImageNotice}
                    </p>
                    <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-blue-100">
                      <div className="h-full w-1/2 animate-pulse rounded-full bg-blue-600" />
                    </div>
                  </div>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2.5 shrink-0">
                {renderStatusBadge(row.id, isBusy ? "starting" : status, t)}

                {onToggleAutoStart && (
                  <button
                    type="button"
                    role="switch"
                    aria-checked={autoStart}
                    aria-label={`${t.autoStartLabel}: ${row.title}`}
                    onClick={() => void onToggleAutoStart(row.id, !autoStart)}
                    disabled={busyServiceId === row.id}
                    data-testid={`autostart-toggle-${row.id}`}
                    className="h-11 min-h-[44px] px-3 text-xs font-medium rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] text-[#334155] hover:bg-[#F1F5F9] transition-colors cursor-pointer flex items-center gap-2 focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none disabled:opacity-60 disabled:cursor-not-allowed"
                  >
                    <span
                      className={`inline-flex h-4 w-7 items-center rounded-full transition-colors ${
                        autoStart ? "bg-emerald-600" : "bg-slate-300"
                      }`}
                      aria-hidden="true"
                    >
                      <span
                        className={`inline-block h-3 w-3 rounded-full bg-white shadow-xs transition-transform ${
                          autoStart ? "translate-x-3.5" : "translate-x-0.5"
                        }`}
                      />
                    </span>
                    <span>{t.autoStartLabel}</span>
                  </button>
                )}

                {(isStoppedOrMissing || needsCompanionInstall) && onActivateService && (
                  <button
                    type="button"
                    onClick={() => void onActivateService(row.id)}
                    disabled={isBusy}
                    data-testid={`activate-btn-${row.id}`}
                    className="h-11 min-h-[44px] px-3.5 text-xs font-medium rounded-lg bg-[#0F172A] text-white hover:bg-[#1E293B] transition-colors cursor-pointer flex items-center gap-1.5 focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none disabled:opacity-60 disabled:cursor-not-allowed"
                  >
                    {isBusy ? (
                      <span
                        className="inline-block h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-t-transparent"
                        aria-hidden="true"
                      />
                    ) : (
                      <span aria-hidden="true">{imageDownloaded ? "▶️" : "⬇️"}</span>
                    )}
                    <span>{imageDownloaded ? t.startService : t.installAndStart}</span>
                  </button>
                )}

                {isRunning && onRestartService && (
                  <button
                    type="button"
                    onClick={() => void onRestartService(row.id)}
                    disabled={isBusy}
                    data-testid={`restart-btn-${row.id}`}
                    className="h-11 min-h-[44px] px-3.5 text-xs font-medium rounded-lg border border-[#CBD5E1] bg-white text-[#0F172A] hover:bg-[#F8FAFC] transition-colors cursor-pointer flex items-center gap-1.5 focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none disabled:opacity-60 disabled:cursor-not-allowed"
                  >
                    <span aria-hidden="true">🔄</span>
                    <span>{t.restartShort}</span>
                  </button>
                )}

                <button
                  type="button"
                  onClick={() => onSelectRollbackTarget({ id: row.id, name: row.title, icon: row.icon })}
                  className="h-11 min-h-[44px] px-3.5 text-xs font-medium rounded-lg border border-[#CBD5E1] bg-white text-[#0F172A] hover:bg-[#F8FAFC] transition-colors cursor-pointer flex items-center gap-1.5 focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none"
                  data-testid={`rollback-btn-${row.id}`}
                >
                  <span aria-hidden="true">⏪</span>
                  <span>{t.rollbackVersion}</span>
                </button>

                <button
                  type="button"
                  onClick={() =>
                    onOpenDestructiveModal({
                      isOpen: true,
                      actionType: "deactivate",
                      serviceId: row.id,
                      serviceName: row.title,
                    })
                  }
                  className="h-11 min-h-[44px] px-3.5 text-xs font-medium rounded-lg border border-rose-200 bg-white text-rose-700 hover:bg-rose-50 transition-colors cursor-pointer flex items-center gap-1.5 focus-visible:ring-2 focus-visible:ring-rose-500 focus-visible:outline-none"
                  data-testid={`deactivate-btn-${row.id}`}
                >
                  <span aria-hidden="true">⏸️</span>
                  <span>{t.deactivateTitle}</span>
                </button>
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
