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

export type InstallState = "installed" | "partial" | "missing";

export interface ServiceRowMeta {
  installState: InstallState;
  allInstalled: boolean;
  anyInstalled: boolean;
  autoStart: boolean;
  reassuranceMessage?: string;
  members: ServiceStatus[];
  missingMembers: ServiceStatus[];
}

export function resolveServiceRowMeta(
  rowId: string,
  services?: ServiceStatus[]
): ServiceRowMeta {
  const members = (services || []).filter((svc) => SERVICE_ID_MAP[svc.id] === rowId);
  if (members.length === 0) {
    return {
      installState: "missing",
      allInstalled: false,
      anyInstalled: false,
      autoStart: false,
      members: [],
      missingMembers: [],
    };
  }

  const isMemberPresent = (svc: ServiceStatus) => {
    const mapped = mapServiceStatus(svc.status, svc.health);
    return Boolean(svc.image_downloaded) || mapped === "healthy" || mapped === "degraded";
  };

  const missingMembers = members.filter((svc) => !isMemberPresent(svc));
  const allInstalled = missingMembers.length === 0;
  const anyInstalled = missingMembers.length < members.length;
  const installState: InstallState = allInstalled
    ? "installed"
    : anyInstalled
    ? "partial"
    : "missing";

  const msg = members.find((svc) => Boolean(svc.reassurance_message))?.reassurance_message;
  return {
    installState,
    allInstalled,
    anyInstalled,
    autoStart: members.some((svc) => Boolean(svc.auto_start)),
    reassuranceMessage: msg,
    members,
    missingMembers,
  };
}

function renderStatusBadge(rowId: string, status: StatusLevel | null, t: DashboardTranslations) {
  if (!status) {
    return (
      <span
        className="inline-flex items-center rounded-full bg-slate-100 px-2.5 py-1 text-xs font-semibold text-slate-500"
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
        className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 border border-emerald-200 px-2.5 py-1 text-xs font-semibold text-emerald-700"
        data-testid={`service-status-${rowId}`}
        data-status="healthy"
      >
        <span aria-hidden="true">●</span>
        <span>{t.runningHealthy}</span>
      </span>
    );
  }
  if (status === "degraded") {
    return (
      <span
        className="inline-flex items-center gap-1.5 rounded-full bg-amber-50 border border-amber-200 px-2.5 py-1 text-xs font-semibold text-amber-700"
        data-testid={`service-status-${rowId}`}
        data-status="degraded"
      >
        <span aria-hidden="true">◆</span>
        <span>{t.serviceStatusDegraded}</span>
      </span>
    );
  }
  if (status === "starting") {
    return (
      <span
        className="inline-flex items-center gap-1.5 rounded-full bg-blue-50 border border-blue-200 px-2.5 py-1 text-xs font-semibold text-blue-700"
        data-testid={`service-status-${rowId}`}
        data-status="starting"
      >
        <span aria-hidden="true">◌</span>
        <span>{t.serviceStatusStarting}</span>
      </span>
    );
  }
  if (status === "stopped") {
    return (
      <span
        className="inline-flex items-center gap-1.5 rounded-full bg-slate-100 border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-600"
        data-testid={`service-status-${rowId}`}
        data-status="stopped"
      >
        <span aria-hidden="true">■</span>
        <span>{t.serviceStatusStopped}</span>
      </span>
    );
  }
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-full bg-rose-50 border border-rose-200 px-2.5 py-1 text-xs font-semibold text-rose-700"
      data-testid={`service-status-${rowId}`}
      data-status="error"
    >
      <span aria-hidden="true">▲</span>
      <span>{t.serviceStatusError}</span>
    </span>
  );
}

function renderMemberChip(svc: ServiceStatus, t: DashboardTranslations) {
  const mapped = mapServiceStatus(svc.status, svc.health);
  const present = Boolean(svc.image_downloaded) || mapped === "healthy" || mapped === "degraded";

  if (!present) {
    return (
      <span
        key={svc.id}
        className="inline-flex items-center gap-1.5 rounded-md border border-blue-200 bg-blue-50/70 px-2 py-0.5 text-[11px] font-medium text-blue-800"
        data-testid={`service-member-${svc.id}`}
        data-member-state="missing"
      >
        <span className="h-1.5 w-1.5 rounded-full bg-blue-400" aria-hidden="true" />
        <span>{svc.name || svc.id}</span>
        <span className="text-blue-600">· {t.notInstalled}</span>
      </span>
    );
  }
  if (mapped === "healthy") {
    return (
      <span
        key={svc.id}
        className="inline-flex items-center gap-1.5 rounded-md border border-emerald-200 bg-emerald-50/70 px-2 py-0.5 text-[11px] font-medium text-emerald-800"
        data-testid={`service-member-${svc.id}`}
        data-member-state="healthy"
      >
        <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
        <span>{svc.name || svc.id}</span>
        <span className="text-emerald-700">· {t.runningHealthy}</span>
      </span>
    );
  }
  if (mapped === "starting") {
    return (
      <span
        key={svc.id}
        className="inline-flex items-center gap-1.5 rounded-md border border-blue-200 bg-blue-50/70 px-2 py-0.5 text-[11px] font-medium text-blue-800"
        data-testid={`service-member-${svc.id}`}
        data-member-state="starting"
      >
        <span className="h-1.5 w-1.5 rounded-full bg-blue-500 animate-pulse" aria-hidden="true" />
        <span>{svc.name || svc.id}</span>
        <span className="text-blue-700">· {t.serviceStatusStarting}</span>
      </span>
    );
  }
  if (mapped === "degraded") {
    return (
      <span
        key={svc.id}
        className="inline-flex items-center gap-1.5 rounded-md border border-amber-200 bg-amber-50/70 px-2 py-0.5 text-[11px] font-medium text-amber-800"
        data-testid={`service-member-${svc.id}`}
        data-member-state="degraded"
      >
        <span className="h-1.5 w-1.5 rounded-full bg-amber-500" aria-hidden="true" />
        <span>{svc.name || svc.id}</span>
        <span className="text-amber-700">· {t.serviceStatusDegraded}</span>
      </span>
    );
  }
  if (mapped === "error") {
    return (
      <span
        key={svc.id}
        className="inline-flex items-center gap-1.5 rounded-md border border-rose-200 bg-rose-50/70 px-2 py-0.5 text-[11px] font-medium text-rose-800"
        data-testid={`service-member-${svc.id}`}
        data-member-state="error"
      >
        <span className="h-1.5 w-1.5 rounded-full bg-rose-500" aria-hidden="true" />
        <span>{svc.name || svc.id}</span>
        <span className="text-rose-700">· {t.serviceStatusError}</span>
      </span>
    );
  }
  return (
    <span
      key={svc.id}
      className="inline-flex items-center gap-1.5 rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-medium text-slate-700"
      data-testid={`service-member-${svc.id}`}
      data-member-state="stopped"
    >
      <span className="h-1.5 w-1.5 rounded-full bg-slate-400" aria-hidden="true" />
      <span>{svc.name || svc.id}</span>
      <span className="text-slate-500">· {t.serviceStatusStopped}</span>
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

  const runningCount = rows.filter((r) => {
    const s = resolveServiceRowStatus(r.id, services);
    return s === "healthy" || s === "degraded";
  }).length;

  return (
    <section className="rounded-xl border border-[#E5E7EB] bg-white p-6 shadow-xs">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold text-[#0F172A]">{t.tabServices}</h1>
          <p className="mt-1 text-xs text-[#64748B]">{t.servicesTabDesc}</p>
        </div>
        {services.length > 0 && (
          <span
            className="inline-flex items-center gap-1.5 rounded-full border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-1 text-xs font-medium text-[#334155]"
            data-testid="services-running-summary"
          >
            <span
              className={`h-2 w-2 rounded-full ${runningCount > 0 ? "bg-emerald-500" : "bg-slate-300"}`}
              aria-hidden="true"
            />
            <span>
              {runningCount} / {rows.length} {t.activeBadge}
            </span>
          </span>
        )}
      </div>

      {errorMessage && (
        <div
          role="alert"
          className="mt-4 rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-800"
          data-testid="services-settings-error"
        >
          {errorMessage}
        </div>
      )}

      <div className="mt-6 flex flex-col gap-3">
        {rows.map((row) => {
          const status = resolveServiceRowStatus(row.id, services);
          const {
            installState,
            allInstalled,
            anyInstalled,
            autoStart,
            reassuranceMessage,
            members,
            missingMembers,
          } = resolveServiceRowMeta(row.id, services);

          const isBusy = busyServiceId === row.id || status === "starting";
          const isRunning = status === "healthy" || status === "degraded";
          const isStoppedOrMissing = !status || status === "stopped" || status === "error";
          const hasInactiveMember = members.some(
            (svc) => svc.status === "inactive" || svc.status === "stopped"
          );
          const needsCompanionInstall = !isStoppedOrMissing && hasInactiveMember;
          const isLlamaMissingModel =
            row.id === "ai" &&
            !allInstalled &&
            (Boolean(reassuranceMessage?.toLowerCase().includes("model")) || status === "degraded");

          const installBadgeLabel =
            installState === "installed"
              ? t.installed
              : installState === "partial"
              ? t.partiallyInstalled
              : t.notInstalled;

          const installBadgeClass =
            installState === "installed"
              ? "bg-slate-100 text-slate-700"
              : installState === "partial"
              ? "bg-amber-50 text-amber-800 border border-amber-200"
              : "bg-blue-50 text-blue-700 border border-blue-200";

          const singleMissingName =
            needsCompanionInstall && missingMembers.length === 1
              ? missingMembers[0].name || missingMembers[0].id
              : null;

          const activateLabel = singleMissingName
            ? t.installMissing.replace("{name}", singleMissingName)
            : allInstalled
            ? t.startService
            : t.installAndStart;

          const disableManageActions = services.length > 0 && !anyInstalled && !isRunning;

          return (
            <div
              key={row.id}
              className="rounded-xl border border-[#E5E7EB] bg-[#FCFDFF] p-4 transition-colors hover:border-[#CBD5E1]"
              data-testid={`service-row-${row.id}`}
            >
              <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                <div className="flex items-start gap-3 min-w-0">
                  <div
                    className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#E5E7EB] bg-white text-xl"
                    aria-hidden="true"
                  >
                    {row.icon}
                  </div>
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-semibold text-[#0F172A]">
                        {row.title} ({row.subtitle})
                      </span>
                      {services.length > 0 && (
                        <span
                          className={`inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ${installBadgeClass}`}
                          data-testid={`service-install-badge-${row.id}`}
                          data-install-state={installState}
                        >
                          {installBadgeLabel}
                        </span>
                      )}
                    </div>
                    <p className="text-xs text-[#64748B] mt-0.5">{row.desc}</p>

                    {members.length > 1 && (
                      <div
                        className="mt-2 flex flex-wrap items-center gap-1.5"
                        data-testid={`service-members-${row.id}`}
                      >
                        {members.map((member) => renderMemberChip(member, t))}
                      </div>
                    )}
                  </div>
                </div>

                <div className="shrink-0 sm:pl-4">
                  {renderStatusBadge(row.id, isBusy ? "starting" : status, t)}
                </div>
              </div>

              {(reassuranceMessage || isLlamaMissingModel) && (
                <div
                  className="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900 flex flex-wrap items-center gap-2"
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
                <div className="mt-3 max-w-sm" role="status">
                  <p className="text-xs text-blue-700">
                    {allInstalled ? t.startingMayTakeMinutes : t.pullingImageNotice}
                  </p>
                  <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-blue-100">
                    <div className="h-full w-1/2 animate-pulse rounded-full bg-blue-600" />
                  </div>
                </div>
              )}

              <div className="mt-3 pt-3 border-t border-[#F1F5F9] flex flex-wrap items-center justify-between gap-2">
                <div>
                  {onToggleAutoStart && (
                    <button
                      type="button"
                      role="switch"
                      aria-checked={autoStart}
                      aria-label={`${t.autoStartLabel}: ${row.title}`}
                      onClick={() => void onToggleAutoStart(row.id, !autoStart)}
                      disabled={busyServiceId === row.id}
                      data-testid={`autostart-toggle-${row.id}`}
                      className="h-11 min-h-[44px] px-3 text-xs font-medium rounded-lg border border-[#E2E8F0] bg-white text-[#334155] hover:bg-[#F1F5F9] transition-colors cursor-pointer flex items-center gap-2 focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none disabled:opacity-60 disabled:cursor-not-allowed"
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
                </div>

                <div className="flex flex-wrap items-center gap-2">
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
                        <span aria-hidden="true">{allInstalled ? "▶️" : "⬇️"}</span>
                      )}
                      <span>{activateLabel}</span>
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
                    disabled={disableManageActions}
                    onClick={() => onSelectRollbackTarget({ id: row.id, name: row.title, icon: row.icon })}
                    className="h-11 min-h-[44px] px-3.5 text-xs font-medium rounded-lg border border-[#CBD5E1] bg-white text-[#0F172A] hover:bg-[#F8FAFC] transition-colors cursor-pointer flex items-center gap-1.5 focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none disabled:opacity-50 disabled:cursor-not-allowed"
                    data-testid={`rollback-btn-${row.id}`}
                  >
                    <span aria-hidden="true">⏪</span>
                    <span>{t.rollbackVersion}</span>
                  </button>

                  <button
                    type="button"
                    disabled={disableManageActions}
                    onClick={() =>
                      onOpenDestructiveModal({
                        isOpen: true,
                        actionType: "deactivate",
                        serviceId: row.id,
                        serviceName: row.title,
                      })
                    }
                    className="h-11 min-h-[44px] px-3.5 text-xs font-medium rounded-lg border border-rose-200 bg-white text-rose-700 hover:bg-rose-50 transition-colors cursor-pointer flex items-center gap-1.5 focus-visible:ring-2 focus-visible:ring-rose-500 focus-visible:outline-none disabled:opacity-50 disabled:cursor-not-allowed"
                    data-testid={`deactivate-btn-${row.id}`}
                  >
                    <span aria-hidden="true">⏸️</span>
                    <span>{t.deactivateTitle}</span>
                  </button>
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
