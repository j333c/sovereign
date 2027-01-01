"use client";

import React from "react";
import type { OpticalStatusResponse } from "@/lib/api";
import { Language, translations } from "@/lib/i18n";

export interface OpticalCardProps {
  status: OpticalStatusResponse | null;
  currentLanguage: Language;
  isEjecting?: boolean;
  onEject: () => Promise<void> | void;
  onOpenSettings: () => void;
}

export function OpticalCard({
  status,
  currentLanguage,
  isEjecting = false,
  onEject,
  onOpenSettings,
}: OpticalCardProps) {
  const t = translations[currentLanguage];
  const driveReady = Boolean(status?.drive_ready);
  const discPresent = Boolean(status?.disc_present);
  const isRipping = status?.state === "ripping";
  const progress = Math.max(0, Math.min(100, Math.round(status?.progress ?? 0)));
  const byoActive = Boolean(status?.byo_lib_active);

  return (
    <section
      className="mt-6 rounded-xl border border-[#E5E7EB] bg-white p-5 shadow-xs"
      aria-label={t.opticalTitle}
      data-testid="optical-card"
    >
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-start gap-3 min-w-0">
          <div
            className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-[#F8F9FA] border border-[#E5E7EB] text-xl"
            aria-hidden="true"
          >
            💿
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-[15px] font-semibold text-[#0F172A] leading-tight">
                {t.opticalTitle}
              </h2>
              <span
                className={`inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ${
                  driveReady
                    ? "bg-emerald-50 text-emerald-700 border border-emerald-200"
                    : "bg-slate-100 text-slate-600"
                }`}
                data-testid="optical-drive-badge"
              >
                {driveReady ? t.opticalDriveReady : t.opticalDriveUnavailable}
              </span>
              {driveReady && (
                <span
                  className={`inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ${
                    byoActive
                      ? "bg-blue-50 text-blue-700 border border-blue-200"
                      : "bg-slate-100 text-slate-600"
                  }`}
                  data-testid="optical-byo-badge"
                >
                  {byoActive ? t.opticalByoActive : t.opticalByoMissing}
                </span>
              )}
            </div>
            <p className="mt-1 text-xs text-[#64748B]">
              {isRipping
                ? `${t.opticalRipping}${status?.disc_label ? `: ${status.disc_label}` : ""} (${progress}%)`
                : discPresent
                ? `${t.opticalDiscInserted}${status?.disc_label ? `: ${status.disc_label}` : ""}${
                    status?.disc_type ? ` (${status.disc_type.toUpperCase()})` : ""
                  }`
                : status?.notice || t.opticalDesc}
            </p>
            {isRipping && (
              <div
                className="mt-2 h-1.5 w-full max-w-md overflow-hidden rounded-full bg-blue-100"
                role="progressbar"
                aria-valuenow={progress}
                aria-valuemin={0}
                aria-valuemax={100}
              >
                <div
                  className="h-full rounded-full bg-blue-600 transition-all duration-300"
                  style={{ width: `${Math.max(2, progress)}%` }}
                />
              </div>
            )}
          </div>
        </div>

        <div className="flex items-center gap-2.5 shrink-0">
          {driveReady ? (
            <button
              type="button"
              onClick={() => void onEject()}
              disabled={isEjecting}
              data-testid="optical-eject-btn"
              className="h-11 min-h-[44px] px-4 rounded-lg border border-[#CBD5E1] bg-white text-xs sm:text-sm font-medium text-[#0F172A] hover:bg-[#F8FAFC] transition-colors cursor-pointer focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none disabled:opacity-60 disabled:cursor-not-allowed"
            >
              {isEjecting ? t.opticalEjecting : t.opticalEject}
            </button>
          ) : (
            <button
              type="button"
              onClick={onOpenSettings}
              data-testid="optical-settings-btn"
              className="h-11 min-h-[44px] px-4 rounded-lg border border-[#CBD5E1] bg-white text-xs sm:text-sm font-medium text-[#0F172A] hover:bg-[#F8FAFC] transition-colors cursor-pointer focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none"
            >
              {t.manageServices}
            </button>
          )}
        </div>
      </div>
    </section>
  );
}
