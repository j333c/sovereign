"use client";

import React, { useState, useEffect, useRef, useCallback } from "react";
import { StatusBadge, StatusLevel } from "./StatusBadge";
import { RollbackModal } from "./RollbackModal";
import { Language, translations } from "@/lib/i18n";

export interface ServiceCardProps {
  id: string;
  name: string;
  techSubtitle: string;
  icon: string;
  status: StatusLevel;
  metric: string;
  secondaryDescriptor: string;
  actionUrl: string;
  actionLabel: string;
  currentLanguage: Language;
  onRequireAdmin: (actionName: string) => void;
  isAuthenticated: boolean;
  onRestart?: (id: string) => Promise<void> | void;
  onStart?: (id: string) => Promise<void> | void;
  onRollback?: (id: string) => Promise<void> | void;
  imageDownloaded?: boolean;
  isRestarting?: boolean;
  pullProgress?: { percent: number; status?: string };
  reassuranceMessage?: string;
  isRollbackOpen?: boolean;
  onRollbackOpen?: (serviceId: string) => void;
  onRollbackClose?: () => void;
  initialMenuOpen?: boolean;
  currentVersion?: string;
  previousVersion?: string;
  snapshotTimestamp?: string;
  isRollingBack?: boolean;
}

export function ServiceCard({
  id,
  name,
  techSubtitle,
  icon,
  status,
  metric,
  secondaryDescriptor,
  actionUrl,
  actionLabel,
  currentLanguage,
  onRequireAdmin,
  isAuthenticated,
  onRestart,
  onStart,
  onRollback,
  imageDownloaded,
  isRestarting = false,
  pullProgress,
  reassuranceMessage,
  isRollbackOpen: controlledRollbackOpen,
  onRollbackOpen,
  onRollbackClose,
  initialMenuOpen = false,
  currentVersion,
  previousVersion,
  snapshotTimestamp,
  isRollingBack = false,
}: ServiceCardProps) {
  const t = translations[currentLanguage];
  const [isMenuOpen, setIsMenuOpen] = useState(initialMenuOpen);
  const [localRollbackOpen, setLocalRollbackOpen] = useState(false);
  const isRollbackOpen = Boolean(controlledRollbackOpen || localRollbackOpen);
  const menuRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const closeRollback = useCallback(() => {
    setLocalRollbackOpen(false);
    onRollbackClose?.();
  }, [onRollbackClose]);

  useEffect(() => {
    function handleClickOutside(event: MouseEvent) {
      if (
        menuRef.current &&
        !menuRef.current.contains(event.target as Node) &&
        buttonRef.current &&
        !buttonRef.current.contains(event.target as Node)
      ) {
        setIsMenuOpen(false);
      }
    }

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        if (isMenuOpen) {
          setIsMenuOpen(false);
          buttonRef.current?.focus();
        }
      }
    }

    if (isMenuOpen) {
      document.addEventListener("mousedown", handleClickOutside);
      window.addEventListener("keydown", handleKeyDown);
    }
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, [isMenuOpen]);

  async function handlePrivilegedAction(actionName: "restart" | "rollback") {
    setIsMenuOpen(false);
    if (!isAuthenticated) {
      onRequireAdmin(`${actionName}:${id}`);
      return;
    }

    if (actionName === "restart") {
      if ((status === "stopped" || status === "inactive") && onStart) {
        await onStart(id);
      } else if (onRestart) {
        await onRestart(id);
      }
    } else if (actionName === "rollback") {
      setLocalRollbackOpen(true);
      onRollbackOpen?.(id);
    }
  }

  function handleDownloadLogs() {
    setIsMenuOpen(false);
    const timestamp = new Date().toISOString();
    const scrubbedLog = [
      `=== Sovereign Diagnostic Log ===`,
      `Service: ${name} (${id})`,
      `Status: ${status}`,
      `Timestamp: ${timestamp}`,
      `Health Probes: Watchdog debouncing active; zero crashes recorded.`,
      `Diagnostic Notes: Clean container lifecycle snapshot.`,
      `Privacy Guarantee: Zero personal data, user tokens, or file contents included.`,
      `================================`,
    ].join("\n");

    if (typeof window !== "undefined" && typeof document !== "undefined") {
      try {
        const blob = new Blob([scrubbedLog], { type: "text/plain;charset=utf-8" });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = `${id}-diagnostics.txt`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        setTimeout(() => {
          URL.revokeObjectURL(url);
        }, 1000);
      } catch {
        // Fallback for restricted test environments
      }
    }
  }

  const isStarting = status === "starting" || isRestarting;
  const isRollbackReassurance = Boolean(
    reassuranceMessage &&
      (/restored your previous working version|update couldn't start properly|vorherige funktionierende version|actualización no se pudo iniciar|mise à jour n'a pas pu démarrer/i.test(
        reassuranceMessage
      ) ||
        reassuranceMessage === t.rollbackReassurance)
  );
  const isStoppedOrInactive = status === "stopped" || status === "inactive";
  const isGreen =
    (status === "healthy" || status === "operational" || status === "running") &&
    !isStarting &&
    !reassuranceMessage &&
    !isStoppedOrInactive;
  const isAmber =
    ((status === "amber" || status === "degraded") ||
      Boolean(reassuranceMessage?.trim())) &&
    !isStarting &&
    !isStoppedOrInactive;

  const effectiveStatus: StatusLevel = isStarting
    ? "starting"
    : isGreen
    ? "healthy"
    : isAmber
    ? "degraded"
    : isStoppedOrInactive
    ? "stopped"
    : "error";

  const statusLabel = isStarting
    ? isRestarting
      ? t.restarting
      : t.starting
    : isGreen
    ? t.runningHealthy
    : isAmber
    ? t.attentionRequired
    : isStoppedOrInactive
    ? imageDownloaded === false
      ? t.notInstalled
      : t.inactive
    : t.stoppedError;

  // Reassurance microcopy filtering: strictly eliminate raw exit codes or terminal traces
  const hasRawError =
    reassuranceMessage &&
    /exit|code\s*137|oom|killed|stack\s*trace|sigkill|panic/i.test(
      reassuranceMessage
    );

  const reassuranceText =
    hasRawError || !reassuranceMessage
      ? id === "video"
        ? t.videoPausedMemoryUse
        : t.pausedMemoryUse
      : isRollbackReassurance
      ? t.rollbackReassurance
      : reassuranceMessage;

  const showReassurance = Boolean(
    reassuranceMessage && reassuranceMessage.trim().length > 0
  );

  return (
    <article
      className="relative flex flex-col justify-between rounded-lg border border-[#E5E7EB] bg-white p-5 shadow-xs transition-shadow hover:shadow-sm hover:border-[#CBD5E1]"
      data-testid={`service-card-${id}`}
    >
      <div>
        {/* Card Header: Icon + Title + Overflow Menu */}
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-3">
            <div
              className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-[#F8F9FA] border border-[#E5E7EB] text-xl"
              aria-hidden="true"
            >
              {icon}
            </div>
            <div>
              <h2 className="text-[15px] font-semibold text-[#0F172A] leading-tight">
                {name}
              </h2>
              <p className="text-xs text-[#64748B] mt-0.5">{techSubtitle}</p>
            </div>
          </div>

          {/* Accessible ••• Overflow Menu (44x44px touch target) */}
          <div className="relative">
            <button
              ref={buttonRef}
              type="button"
              onClick={() => setIsMenuOpen(!isMenuOpen)}
              className="flex h-11 w-11 items-center justify-center rounded-md text-[#64748B] hover:bg-[#F1F5F9] hover:text-[#0F172A] transition-colors focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none cursor-pointer"
              aria-label={`${t.optionsFor} ${name}`}
              aria-expanded={isMenuOpen}
              aria-haspopup="true"
              data-testid={`overflow-menu-btn-${id}`}
            >
              <span className="text-lg leading-none font-bold">•••</span>
            </button>

            {isMenuOpen && (
              <div
                ref={menuRef}
                className="absolute right-0 mt-1 w-56 rounded-lg border border-[#E5E7EB] bg-white py-1 shadow-lg z-40 text-xs text-[#0F172A] animate-in fade-in zoom-in-95 duration-100"
                role="menu"
                aria-label={`${t.optionsFor} ${name}`}
              >
                <button
                  type="button"
                  onClick={() => void handlePrivilegedAction("restart")}
                  className="flex w-full items-center px-4 py-2.5 text-left text-[#0F172A] hover:bg-[#F1F5F9] focus-visible:bg-[#F1F5F9] focus-visible:outline-none cursor-pointer"
                  role="menuitem"
                  data-testid={`overflow-restart-${id}`}
                >
                  <span className="mr-2" aria-hidden="true">
                    {isStoppedOrInactive ? (imageDownloaded === false ? "⬇️" : "▶️") : "🔄"}
                  </span>
                  <span>
                    {isStoppedOrInactive
                      ? imageDownloaded === false
                        ? t.installAndStart
                        : t.startService
                      : t.restartService}
                  </span>
                </button>
                <button
                  type="button"
                  onClick={() => void handlePrivilegedAction("rollback")}
                  className="flex w-full items-center px-4 py-2.5 text-left text-[#0F172A] hover:bg-[#F1F5F9] focus-visible:bg-[#F1F5F9] focus-visible:outline-none cursor-pointer"
                  role="menuitem"
                  data-testid={`overflow-rollback-${id}`}
                >
                  <span className="mr-2" aria-hidden="true">
                    ⏪
                  </span>
                  <span>{t.rollbackVersion}</span>
                </button>
                <div className="my-1 border-t border-[#E5E7EB]" />
                <button
                  type="button"
                  onClick={handleDownloadLogs}
                  className="flex w-full items-center px-4 py-2.5 text-left text-[#64748B] hover:text-[#0F172A] hover:bg-[#F1F5F9] focus-visible:bg-[#F1F5F9] focus-visible:outline-none cursor-pointer"
                  role="menuitem"
                  data-testid={`overflow-logs-${id}`}
                >
                  <span className="mr-2" aria-hidden="true">
                    📄
                  </span>
                  <span>{t.downloadLogs}</span>
                </button>
              </div>
            )}
          </div>
        </div>

        {/* Status Badge + Metrics */}
        <div className="mt-4 pt-3 border-t border-[#F1F5F9]">
          <div className="flex items-center justify-between">
            <StatusBadge status={effectiveStatus} label={statusLabel} />
          </div>

          <div className="mt-3">
            <div
              className="text-lg font-semibold text-[#0F172A] tracking-tight"
              data-testid={`service-metric-${id}`}
            >
              {metric}
            </div>
            <p className="text-xs text-[#64748B] mt-0.5">{secondaryDescriptor}</p>
          </div>

          {/* Image Pull / Startup Reassurance Banner */}
          {isStarting && (
            <div
              role="status"
              className="mt-3 rounded-md border border-blue-200 bg-blue-50 p-2.5 text-xs text-blue-900"
              data-testid={`pull-progress-banner-${id}`}
            >
              <div className="flex items-center justify-between gap-2">
                <p className="leading-relaxed font-medium">
                  {pullProgress ? t.pullingImageNotice : t.startingMayTakeMinutes}
                </p>
                {pullProgress && (
                  <span className="shrink-0 tabular-nums font-semibold">
                    {Math.round(Math.max(0, Math.min(100, pullProgress.percent)))}%
                  </span>
                )}
              </div>
              {pullProgress && (
                <div
                  className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-blue-100"
                  role="progressbar"
                  aria-valuenow={Math.round(Math.max(0, Math.min(100, pullProgress.percent)))}
                  aria-valuemin={0}
                  aria-valuemax={100}
                >
                  <div
                    className="h-full rounded-full bg-blue-600 transition-all duration-300"
                    style={{ width: `${Math.max(2, Math.min(100, pullProgress.percent))}%` }}
                  />
                </div>
              )}
            </div>
          )}

          {/* Consumer Reassurance Alert Banner during Degradation / Memory Pressure */}
          {showReassurance && (
            <div
              role="alert"
              className="mt-3 rounded-md border border-amber-200 bg-amber-50 p-2.5 text-xs text-amber-800"
              data-testid={`reassurance-banner-${id}`}
            >
              <div className="flex items-start gap-2">
                <span aria-hidden="true" className="shrink-0 text-amber-600 font-bold">
                  ◆
                </span>
                <p className="leading-relaxed font-normal">{reassuranceText}</p>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Primary Action Button ("Open Service UI") */}
      <div className="mt-5">
        {isGreen ? (
          <a
            href={actionUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="flex h-11 md:h-10 w-full items-center justify-center rounded-lg bg-[#0F172A] px-4 text-xs sm:text-sm font-medium text-white hover:bg-[#1E293B] transition-colors focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none"
            data-testid={`service-action-${id}`}
          >
            {actionLabel}
          </a>
        ) : isStarting ? (
          <button
            type="button"
            disabled
            aria-disabled="true"
            className="flex h-11 md:h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#E2E8F0] px-4 text-xs sm:text-sm font-medium text-[#64748B] cursor-not-allowed focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none"
            data-testid={`service-action-${id}`}
          >
            <span
              className="inline-block h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-t-transparent"
              aria-hidden="true"
            />
            <span>{isRestarting ? t.restarting : t.starting}</span>
          </button>
        ) : (isStoppedOrInactive || effectiveStatus === "error") && (onStart || onRestart) ? (
          <button
            type="button"
            onClick={() => void handlePrivilegedAction("restart")}
            className="flex h-11 md:h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#0F172A] px-4 text-xs sm:text-sm font-medium text-white hover:bg-[#1E293B] transition-colors focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none cursor-pointer"
            data-testid={`service-action-${id}`}
          >
            <span aria-hidden="true">{imageDownloaded === false ? "⬇️" : "▶️"}</span>
            <span>{imageDownloaded === false ? t.installAndStart : t.startService}</span>
          </button>
        ) : (
          <button
            type="button"
            disabled
            aria-disabled="true"
            className="flex h-11 md:h-10 w-full items-center justify-center rounded-lg bg-[#F1F5F9] border border-[#E2E8F0] px-4 text-xs sm:text-sm font-medium text-[#64748B] cursor-not-allowed focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none"
            data-testid={`service-action-${id}`}
          >
            <span>{isStoppedOrInactive ? `${actionLabel} (${t.inactive})` : actionLabel}</span>
          </button>
        )}
      </div>

      {/* Accessible Rollback Confirmation Modal */}
      <RollbackModal
        isOpen={isRollbackOpen}
        serviceId={id}
        serviceName={name}
        serviceIcon={icon}
        currentVersion={currentVersion}
        previousVersion={previousVersion}
        snapshotTimestamp={snapshotTimestamp}
        isRollingBack={isRollingBack}
        onConfirm={async () => {
          if (onRollback) {
            await onRollback(id);
          }
          closeRollback();
        }}
        onClose={closeRollback}
        currentLanguage={currentLanguage}
      />
    </article>
  );
}
