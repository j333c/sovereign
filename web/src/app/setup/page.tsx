"use client";

import React, { useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import {
  apiClient as defaultApiClient,
  SovereignApiClient,
  DiskInfo,
  ProblemDetailsError,
  StorageNASShareInfo,
} from "@/lib/api";
import { getInitialLanguage, normalizeLanguageTag, persistLanguage } from "@/lib/i18n";
import { setupTranslations as translations } from "@/lib/i18n/setup";

export type SupportedLanguage = "en" | "de" | "es" | "fr";

export interface SetupPageProps {
  apiClientOverride?: SovereignApiClient;
  routerOverride?: { replace: (url: string) => void; push?: (url: string) => void };
  initialStep?: number;
  initialLanguage?: SupportedLanguage;
}

export function SetupScreen(props: SetupPageProps) {
  const router = props.routerOverride;
  const client = props.apiClientOverride ?? defaultApiClient;

  const [step, setStep] = useState<number>(props.initialStep ?? 1);
  const explicitLang = normalizeLanguageTag(props.initialLanguage);
  const [language, setLanguage] = useState<SupportedLanguage>(explicitLang ?? "en");
  const t = translations[language] || translations.en;

  useEffect(() => {
    if (explicitLang) return;
    const detected = getInitialLanguage();
    if (detected !== language) {
      setLanguage(detected);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [explicitLang]);

  const handleLanguageChange = (newLang: SupportedLanguage) => {
    setLanguage(newLang);
    persistLanguage(newLang);
  };

  // If already configured, redirect to operational dashboard
  useEffect(() => {
    let isMounted = true;
    client
      .getSetupStatus()
      .then((res) => {
        if (!isMounted) return;
        if (res.is_configured && router) {
          if (typeof router.replace === "function") {
            router.replace("/");
          } else if (typeof router.push === "function") {
            router.push("/");
          }
        }
      })
      .catch(() => {});

    return () => {
      isMounted = false;
    };
  }, [client, router]);

  // Step 2 state
  const [hostname, setHostname] = useState("sovereign.local");
  const [fallbackUrl, setFallbackUrl] = useState<string>("");

  useEffect(() => {
    let active = true;
    client
      .getIngressStatus()
      .then((res) => {
        if (!active) return;
        if (res.hostname) setHostname(res.hostname);
        if (res.fallback_url) setFallbackUrl(res.fallback_url);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [client]);

  // Step 3 state
  const [storageMode, setStorageMode] = useState<"local" | "nas">("local");
  const [disks, setDisks] = useState<DiskInfo[]>([]);
  const [selectedDisk, setSelectedDisk] = useState<string>("/dev/nvme0n1");
  const [diskInitSuccess, setDiskInitSuccess] = useState(false);
  const [diskInitLoading, setDiskInitLoading] = useState(false);

  const [nasType, setNasType] = useState<"smb" | "nfs">("smb");
  const [nasHost, setNasHost] = useState("");
  const [nasShare, setNasShare] = useState("");
  const [nasSubfolder, setNasSubfolder] = useState("");
  const [nasTargetPath, setNasTargetPath] = useState("/data/media");
  const [nasUser, setNasUser] = useState("");
  const [nasPass, setNasPass] = useState("");
  const [nasTestStatus, setNasTestStatus] = useState<string | null>(null);
  const [nasTestError, setNasTestError] = useState<string | null>(null);
  const [nasTesting, setNasTesting] = useState(false);
  const [nasMountSuccess, setNasMountSuccess] = useState(false);
  const [nasMounting, setNasMounting] = useState(false);
  const [nasShares, setNasShares] = useState<StorageNASShareInfo[]>([]);
  const [nasBrowsing, setNasBrowsing] = useState(false);
  const [nasBrowseError, setNasBrowseError] = useState<string | null>(null);

  // Step 4 state
  const [features, setFeatures] = useState<{
    video: boolean;
    audio: boolean;
    dms: boolean;
    ai: boolean;
  }>({
    video: true,
    audio: true,
    dms: true,
    ai: true,
  });

  // Step 5 state
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [email, setEmail] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  // Fetch block devices on step 3 load
  useEffect(() => {
    if (step === 3 && storageMode === "local") {
      let isMounted = true;
      client
        .getDisks()
        .then((res) => {
          if (!isMounted) return;
          if (res.disks && res.disks.length > 0) {
            setDisks(res.disks);
            setSelectedDisk(res.disks[0].path);
          }
        })
        .catch(() => {
          // Keep default disk fallback
        });
      return () => {
        isMounted = false;
      };
    }
  }, [step, storageMode, client]);

  // Handle local disk initialize
  const handleInitializeDisk = async () => {
    setDiskInitLoading(true);
    setErrorMsg(null);
    try {
      await client.initializeStorage({ device: selectedDisk });
      setDiskInitSuccess(true);
    } catch (err: unknown) {
      if (err instanceof ProblemDetailsError) {
        setErrorMsg(err.detail);
      } else {
        setErrorMsg("Storage initialization failed. Please check device.");
      }
    } finally {
      setDiskInitLoading(false);
    }
  };

  // Handle NAS share discovery
  const handleBrowseNASShares = async () => {
    if (!nasHost.trim()) return;
    setNasBrowsing(true);
    setNasBrowseError(null);
    setNasTestError(null);
    try {
      const res = await client.listNASShares({
        type: nasType,
        host: nasHost.trim(),
        username: nasUser,
        password: nasPass,
      });
      setNasShares(res.shares || []);
      if (!res.shares || res.shares.length === 0) {
        setNasBrowseError(t.nasNoSharesFound);
      }
    } catch (err: unknown) {
      setNasShares([]);
      if (err instanceof ProblemDetailsError) {
        setNasBrowseError(err.detail);
      } else {
        setNasBrowseError("Unable to browse shares on this host. Check address and credentials.");
      }
    } finally {
      setNasBrowsing(false);
    }
  };

  // Handle NAS test
  const handleTestNAS = async () => {
    setNasTesting(true);
    setNasTestError(null);
    setNasTestStatus(null);
    try {
      const res = await client.testNAS({
        type: nasType,
        host: nasHost,
        share: nasShare,
        subfolder: nasSubfolder.trim() || undefined,
        username: nasUser,
        password: nasPass,
      });
      if (res.success) {
        setNasTestStatus(t.nasTestSuccess);
      } else {
        setNasTestError(res.message);
      }
    } catch (err: unknown) {
      if (err instanceof ProblemDetailsError) {
        setNasTestError(err.detail);
      } else {
        setNasTestError("NAS connection failed. Check host and credentials.");
      }
    } finally {
      setNasTesting(false);
    }
  };

  // Handle NAS mount
  const handleMountNAS = async () => {
    setNasMounting(true);
    setNasTestError(null);
    try {
      await client.mountNAS({
        type: nasType,
        host: nasHost,
        share: nasShare,
        subfolder: nasSubfolder.trim() || undefined,
        target_path: nasTargetPath,
        username: nasUser,
        password: nasPass,
      });
      setNasMountSuccess(true);
    } catch (err: unknown) {
      if (err instanceof ProblemDetailsError) {
        setNasTestError(err.detail);
      } else {
        setNasTestError(t.errNasMountFailed);
      }
    } finally {
      setNasMounting(false);
    }
  };

  // Handle Step 5 completion
  const handleCompleteSetup = async () => {
    setErrorMsg(null);

    if (password.length < 8) {
      setErrorMsg(t.errPasswordShort);
      return;
    }

    if (password !== confirmPassword) {
      setErrorMsg(t.errPasswordMismatch);
      return;
    }

    const emailValid = email.includes("@") && email.includes(".");
    if (!emailValid) {
      setErrorMsg(t.errInvalidEmail);
      return;
    }

    setIsSubmitting(true);

    try {
      const selectedFeatureList: string[] = [];
      if (features.video) selectedFeatureList.push("video");
      if (features.audio) selectedFeatureList.push("audio");
      if (features.dms) selectedFeatureList.push("dms");
      if (features.ai) selectedFeatureList.push("ai");

      await client.completeSetup({
        username: "admin",
        password,
        email,
        language,
        features: selectedFeatureList,
        hostname,
      });

      if (router) {
        if (typeof router.replace === "function") {
          router.replace("/");
        } else if (typeof router.push === "function") {
          router.push("/");
        }
      }
    } catch (err: unknown) {
      if (err instanceof ProblemDetailsError) {
        setErrorMsg(err.detail);
      } else {
        setErrorMsg(t.errSetupFailed);
      }
      setIsSubmitting(false);
    }
  };

  return (
    <main className="flex min-h-screen flex-col items-center justify-center p-4 sm:p-8 bg-[var(--canvas)]">
      <div className="w-full max-w-xl rounded-xl border border-[var(--border)] bg-[var(--surface)] p-6 sm:p-8 shadow-sm">
        {/* Wizard Header */}
        <div className="pb-6 border-b border-[var(--border)]">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold tracking-wider uppercase text-[var(--accent-blue)]">
              {t.stepIndicator(step, 5)}
            </span>
            <span className="text-xs text-[var(--text-muted)] font-mono">
              {fallbackUrl ? `${hostname} · ${fallbackUrl}` : hostname}
            </span>
          </div>
          {/* Progress Bar */}
          <div className="mt-3 h-1.5 w-full rounded-full bg-[var(--border-subtle)] overflow-hidden">
            <div
              className="h-full bg-[var(--accent-blue)] transition-all duration-300"
              style={{ width: `${(step / 5) * 100}%` }}
              role="progressbar"
              aria-valuenow={step}
              aria-valuemin={1}
              aria-valuemax={5}
            />
          </div>
          <h1 className="mt-4 text-xl font-semibold tracking-tight text-[var(--text-primary)]">
            {step === 1 && t.step1Title}
            {step === 2 && t.step2Title}
            {step === 3 && t.step3Title}
            {step === 4 && t.step4Title}
            {step === 5 && t.step5Title}
          </h1>
          <p className="mt-1 text-sm text-[var(--text-muted)] leading-relaxed">
            {step === 1 && t.step1Desc}
            {step === 2 && t.step2Desc}
            {step === 3 && t.step3Desc}
            {step === 4 && t.step4Desc}
            {step === 5 && t.step5Desc}
          </p>
        </div>

        {/* Wizard Body Steps */}
        <div className="py-6">
          {/* STEP 1: Language Selection */}
          {step === 1 && (
            <div className="space-y-3" role="radiogroup" aria-label={t.step1Title}>
              {(
                [
                  { code: "en", label: t.langEn, flag: "🇬🇧" },
                  { code: "de", label: t.langDe, flag: "🇩🇪" },
                  { code: "es", label: t.langEs, flag: "🇪🇸" },
                  { code: "fr", label: t.langFr, flag: "🇫🇷" },
                ] as const
              ).map((item) => (
                <button
                  key={item.code}
                  type="button"
                  onClick={() => handleLanguageChange(item.code)}
                  className={`w-full flex items-center justify-between p-4 rounded-lg border text-left transition-all ${
                    language === item.code
                      ? "border-[var(--accent-blue)] bg-blue-50/30 text-[var(--text-primary)] font-medium ring-1 ring-[var(--accent-blue)]"
                      : "border-[var(--border)] hover:bg-[var(--border-subtle)] text-[var(--text-primary)]"
                  }`}
                >
                  <span className="flex items-center gap-3">
                    <span className="text-xl">{item.flag}</span>
                    <span className="text-sm">{item.label}</span>
                  </span>
                  {language === item.code && (
                    <span className="h-2 w-2 rounded-full bg-[var(--accent-blue)]" />
                  )}
                </button>
              ))}
            </div>
          )}

          {/* STEP 2: Network Verification */}
          {step === 2 && (
            <div className="space-y-6">
              <div className="flex items-start gap-4 p-4 rounded-lg bg-emerald-50 border border-emerald-200">
                <span className="mt-0.5 text-emerald-600 text-lg">●</span>
                <div>
                  <h3 className="text-sm font-semibold text-emerald-950">
                    {t.networkStatus}
                  </h3>
                  <p className="mt-0.5 text-xs text-emerald-800">
                    {t.networkStatusDesc}
                    {fallbackUrl ? ` (${fallbackUrl})` : ""}
                  </p>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-[var(--text-muted)] mb-1.5">
                  {t.hostnameLabel}
                </label>
                <input
                  type="text"
                  value={hostname}
                  onChange={(e) => setHostname(e.target.value)}
                  className="w-full rounded-lg border border-[var(--border)] p-3 text-sm font-mono text-[var(--text-primary)] bg-[var(--surface)] focus:outline-none focus:ring-2 focus:ring-[var(--focus-ring)]"
                />
              </div>

              {fallbackUrl && (
                <div className="rounded-lg border border-[var(--border)] bg-[var(--canvas)] p-3.5 text-xs">
                  <span className="block font-medium text-[var(--text-muted)]">
                    {t.directIpFallbackLabel}
                  </span>
                  <span className="mt-1 block font-mono font-semibold text-[var(--text-primary)]">
                    {fallbackUrl}
                  </span>
                </div>
              )}
            </div>
          )}

          {/* STEP 3: Storage Configuration */}
          {step === 3 && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3">
                <button
                  type="button"
                  onClick={() => setStorageMode("local")}
                  className={`p-3 rounded-lg border text-left text-xs font-medium transition-all ${
                    storageMode === "local"
                      ? "border-[var(--accent-blue)] bg-blue-50/40 text-[var(--text-primary)] ring-1 ring-[var(--accent-blue)]"
                      : "border-[var(--border)] hover:bg-[var(--border-subtle)] text-[var(--text-muted)]"
                  }`}
                >
                  {t.storageLocalOption}
                </button>
                <button
                  type="button"
                  onClick={() => setStorageMode("nas")}
                  className={`p-3 rounded-lg border text-left text-xs font-medium transition-all ${
                    storageMode === "nas"
                      ? "border-[var(--accent-blue)] bg-blue-50/40 text-[var(--text-primary)] ring-1 ring-[var(--accent-blue)]"
                      : "border-[var(--border)] hover:bg-[var(--border-subtle)] text-[var(--text-muted)]"
                  }`}
                >
                  {t.storageNASOption}
                </button>
              </div>

              {storageMode === "local" && (
                <div className="space-y-4 pt-2">
                  <div>
                    <label className="block text-xs font-medium text-[var(--text-muted)] mb-1.5">
                      {t.localDiskLabel}
                    </label>
                    <select
                      value={selectedDisk}
                      onChange={(e) => {
                        setSelectedDisk(e.target.value);
                        setDiskInitSuccess(false);
                      }}
                      className="w-full rounded-lg border border-[var(--border)] p-3 text-sm text-[var(--text-primary)] bg-[var(--surface)] focus:outline-none focus:ring-2 focus:ring-[var(--focus-ring)]"
                    >
                      {disks.length > 0 ? (
                        disks.map((d) => (
                          <option key={d.path} value={d.path}>
                            {d.path} - {d.model || d.name} ({(d.size_bytes / 1e9).toFixed(1)} GB)
                          </option>
                        ))
                      ) : (
                        <option value="/dev/nvme0n1">/dev/nvme0n1 - Internal NVMe Pool (1.0 TB)</option>
                      )}
                    </select>
                  </div>

                  <button
                    type="button"
                    onClick={handleInitializeDisk}
                    disabled={diskInitLoading || diskInitSuccess}
                    className="w-full rounded-lg bg-[var(--action-secondary)] border border-[var(--border)] hover:bg-[var(--border-subtle)] text-xs font-medium text-[var(--text-primary)] py-2.5 transition-colors disabled:opacity-50"
                  >
                    {diskInitLoading ? "Formatting..." : diskInitSuccess ? "✓ " + t.diskInitialized : t.initializeDiskBtn}
                  </button>

                  {diskInitSuccess && (
                    <p className="text-xs text-emerald-700 font-medium">
                      ✓ {t.diskInitialized}
                    </p>
                  )}
                </div>
              )}

              {storageMode === "nas" && (
                <div className="space-y-3 pt-2">
                  <div className="grid grid-cols-2 gap-3">
                    <div>
                      <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                        {t.nasTypeLabel}
                      </label>
                      <select
                        value={nasType}
                        onChange={(e) => setNasType(e.target.value as "smb" | "nfs")}
                        className="w-full rounded-lg border border-[var(--border)] p-2 text-xs text-[var(--text-primary)] bg-[var(--surface)]"
                      >
                        <option value="smb">SMB / CIFS (Windows/Samba)</option>
                        <option value="nfs">NFS (Network File System)</option>
                      </select>
                    </div>
                    <div>
                      <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                        {t.nasHostLabel}
                      </label>
                      <input
                        type="text"
                        placeholder="192.168.1.100"
                        value={nasHost}
                        onChange={(e) => {
                          setNasHost(e.target.value);
                          setNasMountSuccess(false);
                        }}
                        className="w-full rounded-lg border border-[var(--border)] p-2 text-xs text-[var(--text-primary)] bg-[var(--surface)]"
                      />
                    </div>
                  </div>

                  <div>
                    <button
                      type="button"
                      onClick={handleBrowseNASShares}
                      disabled={nasBrowsing || !nasHost.trim()}
                      className="w-full rounded-lg bg-[var(--action-secondary)] border border-[var(--border-active)] py-2 text-xs font-semibold text-[var(--text-primary)] hover:bg-[var(--border-subtle)] disabled:opacity-50 cursor-pointer"
                    >
                      {nasBrowsing ? t.browsingShares : t.browseSharesBtn}
                    </button>
                  </div>

                  {nasShares.length > 0 && (
                    <div className="rounded-lg border border-[var(--border)] bg-[var(--canvas)] p-2.5">
                      <span className="block text-[11px] font-medium text-[var(--text-muted)] mb-1.5">
                        {t.nasDiscoveredSharesLabel}
                      </span>
                      <div className="flex flex-wrap gap-1.5">
                        {nasShares.map((s) => (
                          <button
                            key={`${s.type}-${s.name}`}
                            type="button"
                            onClick={() => {
                              setNasShare(s.name);
                              setNasMountSuccess(false);
                            }}
                            className={`rounded-md border px-2.5 py-1 text-xs font-mono cursor-pointer ${
                              nasShare === s.name
                                ? "border-[var(--accent-blue)] bg-blue-50 text-blue-800 font-semibold"
                                : "border-[var(--border-active)] bg-white text-[var(--text-primary)] hover:bg-[var(--border-subtle)]"
                            }`}
                          >
                            {s.name}
                          </button>
                        ))}
                      </div>
                    </div>
                  )}

                  {nasBrowseError && (
                    <p className="text-xs text-red-600 font-medium">▲ {nasBrowseError}</p>
                  )}

                  <div>
                    <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                      {t.nasShareLabel}
                    </label>
                    <input
                      type="text"
                      placeholder="media"
                      value={nasShare}
                      onChange={(e) => {
                        setNasShare(e.target.value);
                        setNasMountSuccess(false);
                      }}
                      className="w-full rounded-lg border border-[var(--border)] p-2 text-xs text-[var(--text-primary)] bg-[var(--surface)]"
                    />
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                        {t.nasSubfolderLabel}
                      </label>
                      <input
                        type="text"
                        placeholder="Media/Movies"
                        value={nasSubfolder}
                        onChange={(e) => {
                          setNasSubfolder(e.target.value);
                          setNasMountSuccess(false);
                        }}
                        className="w-full rounded-lg border border-[var(--border)] p-2 text-xs text-[var(--text-primary)] bg-[var(--surface)]"
                      />
                      <span className="mt-0.5 block text-[11px] text-[var(--text-muted)]">
                        {t.nasSubfolderHint}
                      </span>
                    </div>
                    <div>
                      <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                        {t.nasTargetLabel}
                      </label>
                      <select
                        value={nasTargetPath}
                        onChange={(e) => {
                          setNasTargetPath(e.target.value);
                          setNasMountSuccess(false);
                        }}
                        className="w-full rounded-lg border border-[var(--border)] p-2 text-xs text-[var(--text-primary)] bg-[var(--surface)]"
                      >
                        <option value="/data/media">{t.nasTargetAllMedia}</option>
                        <option value="/data/media/movies">{t.nasTargetMovies}</option>
                        <option value="/data/media/tv">{t.nasTargetTV}</option>
                        <option value="/data/media/music">{t.nasTargetMusic}</option>
                        <option value="/data/media/audiobooks">{t.nasTargetAudiobooks}</option>
                        <option value="/data/documents">{t.nasTargetDocuments}</option>
                        <option value="/data/media/staging/discs">{t.nasTargetDiscRips}</option>
                      </select>
                    </div>
                  </div>

                  {nasType === "smb" && (
                    <div className="grid grid-cols-2 gap-3">
                      <div>
                        <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                          {t.nasUserLabel}
                        </label>
                        <input
                          type="text"
                          value={nasUser}
                          onChange={(e) => setNasUser(e.target.value)}
                          className="w-full rounded-lg border border-[var(--border)] p-2 text-xs text-[var(--text-primary)] bg-[var(--surface)]"
                        />
                      </div>
                      <div>
                        <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                          {t.nasPassLabel}
                        </label>
                        <input
                          type="password"
                          value={nasPass}
                          onChange={(e) => setNasPass(e.target.value)}
                          className="w-full rounded-lg border border-[var(--border)] p-2 text-xs text-[var(--text-primary)] bg-[var(--surface)]"
                        />
                      </div>
                    </div>
                  )}

                  <div className="flex gap-2 pt-2">
                    <button
                      type="button"
                      onClick={handleTestNAS}
                      disabled={nasTesting || !nasHost}
                      className="flex-1 rounded-lg bg-[var(--action-secondary)] border border-[var(--border)] py-2 text-xs font-medium text-[var(--text-primary)] hover:bg-[var(--border-subtle)] disabled:opacity-50"
                    >
                      {nasTesting ? t.testingNAS : t.testNASBtn}
                    </button>
                    <button
                      type="button"
                      onClick={handleMountNAS}
                      disabled={nasMounting || !nasHost || nasMountSuccess}
                      className="flex-1 rounded-lg bg-[var(--action-primary)] text-white py-2 text-xs font-medium hover:bg-slate-800 disabled:opacity-50"
                    >
                      {nasMounting ? t.mountingNAS : nasMountSuccess ? "✓ Mounted" : t.mountNASBtn}
                    </button>
                  </div>

                  {nasTestStatus && (
                    <p className="text-xs text-emerald-700 font-medium">✓ {nasTestStatus}</p>
                  )}
                  {nasTestError && (
                    <p className="text-xs text-red-600 font-medium">▲ {nasTestError}</p>
                  )}
                  {nasMountSuccess && (
                    <p className="text-xs text-emerald-700 font-medium">✓ {t.nasMounted}</p>
                  )}
                </div>
              )}
            </div>
          )}

          {/* STEP 4: Feature Checklist */}
          {step === 4 && (
            <div className="space-y-3">
              {[
                {
                  id: "video" as const,
                  title: t.featVideo,
                  desc: t.featVideoDesc,
                  checked: features.video,
                },
                {
                  id: "audio" as const,
                  title: t.featAudio,
                  desc: t.featAudioDesc,
                  checked: features.audio,
                },
                {
                  id: "dms" as const,
                  title: t.featDMS,
                  desc: t.featDMSDesc,
                  checked: features.dms,
                },
                {
                  id: "ai" as const,
                  title: t.featAI,
                  desc: t.featAIDesc,
                  checked: features.ai,
                },
              ].map((feat) => (
                <label
                  key={feat.id}
                  className={`flex items-start gap-3 p-4 rounded-lg border cursor-pointer transition-all ${
                    feat.checked
                      ? "border-[var(--accent-blue)] bg-blue-50/20"
                      : "border-[var(--border)] hover:bg-[var(--border-subtle)]"
                  }`}
                >
                  <input
                    type="checkbox"
                    checked={feat.checked}
                    onChange={(e) =>
                      setFeatures((prev) => ({
                        ...prev,
                        [feat.id]: e.target.checked,
                      }))
                    }
                    className="mt-1 h-4 w-4 rounded border-gray-300 text-[var(--accent-blue)] focus:ring-[var(--focus-ring)]"
                  />
                  <div className="flex-1">
                    <span className="text-sm font-medium text-[var(--text-primary)]">
                      {feat.title}
                    </span>
                    <p className="text-xs text-[var(--text-muted)] mt-0.5">
                      {feat.desc}
                    </p>
                  </div>
                </label>
              ))}
            </div>
          )}

          {/* STEP 5: Admin Account */}
          {step === 5 && (
            <div className="space-y-4">
              <div>
                <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                  {t.passwordLabel}
                </label>
                <input
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••••••"
                  className="w-full rounded-lg border border-[var(--border)] p-3 text-sm text-[var(--text-primary)] bg-[var(--surface)] focus:outline-none focus:ring-2 focus:ring-[var(--focus-ring)]"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                  {t.confirmPasswordLabel}
                </label>
                <input
                  type="password"
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  placeholder="••••••••••••"
                  className="w-full rounded-lg border border-[var(--border)] p-3 text-sm text-[var(--text-primary)] bg-[var(--surface)] focus:outline-none focus:ring-2 focus:ring-[var(--focus-ring)]"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-[var(--text-muted)] mb-1">
                  {t.emailLabel}
                </label>
                <input
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="alex@family.net"
                  className="w-full rounded-lg border border-[var(--border)] p-3 text-sm text-[var(--text-primary)] bg-[var(--surface)] focus:outline-none focus:ring-2 focus:ring-[var(--focus-ring)]"
                />
                <p className="mt-1 text-xs text-[var(--text-muted)]">
                  {t.emailHint}
                </p>
              </div>
            </div>
          )}

          {errorMsg && (
            <div className="mt-4 p-3 rounded-lg bg-red-50 border border-red-200 text-xs text-red-700 font-medium">
              ▲ {errorMsg}
            </div>
          )}
        </div>

        {/* Wizard Footer Controls */}
        <div className="pt-4 border-t border-[var(--border)] flex items-center justify-between">
          {step > 1 ? (
            <button
              type="button"
              onClick={() => {
                setErrorMsg(null);
                setStep((s) => s - 1);
              }}
              disabled={isSubmitting}
              className="px-4 py-2 text-xs font-medium text-[var(--text-primary)] hover:bg-[var(--border-subtle)] rounded-lg border border-[var(--border)] transition-colors"
            >
              {t.back}
            </button>
          ) : (
            <div />
          )}

          {step < 5 ? (
            <button
              type="button"
              onClick={() => {
                setErrorMsg(null);
                if (step === 2) {
                  const trimmed = hostname.trim();
                  const validHostname = /^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)*$/.test(trimmed);
                  if (!validHostname) {
                    setErrorMsg("Please enter a valid hostname (e.g. sovereign.local).");
                    return;
                  }
                }
                if (step === 3) {
                  if (storageMode === "local" && !diskInitSuccess) {
                    setErrorMsg("Please initialize your local storage before continuing.");
                    return;
                  }
                  if (storageMode === "nas" && !nasMountSuccess) {
                    setErrorMsg("Please mount your network storage before continuing.");
                    return;
                  }
                }
                setStep((s) => s + 1);
              }}
              className="px-5 py-2 text-xs font-medium text-white bg-[var(--action-primary)] hover:bg-slate-800 rounded-lg transition-colors shadow-sm"
            >
              {t.next}
            </button>
          ) : (
            <button
              type="button"
              onClick={handleCompleteSetup}
              disabled={isSubmitting}
              className="px-5 py-2 text-xs font-medium text-white bg-[var(--action-primary)] hover:bg-slate-800 rounded-lg transition-colors shadow-sm disabled:opacity-50"
            >
              {isSubmitting ? t.completing : t.complete}
            </button>
          )}
        </div>
      </div>
    </main>
  );
}

export default function SetupPage() {
  const router = useRouter();
  return <SetupScreen routerOverride={router} />;
}
