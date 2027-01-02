"use client";

import React, { useEffect, useState, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import {
  apiClient as defaultApiClient,
  SovereignApiClient,
  TelemetryUpdate,
  ProblemDetailsError,
  ServiceHealthChangedEvent,
  ServiceErrorEvent,
  DMSMailboxStatusEvent,
  AIStatusResponse,
  OpticalStatusResponse,
} from "@/lib/api";
import { Language, translations, getInitialLanguage, normalizeLanguageTag, persistLanguage } from "@/lib/i18n";
import {
  SERVICE_ID_MAP as serviceIdMap,
  BACKEND_SERVICE_MAP as backendServiceMap,
  LIFECYCLE_SERVICE_MAP as lifecycleServiceMap,
  mapServiceStatus,
} from "@/lib/service-status";
import { useTelemetry, ServicePullProgressEvent } from "@/lib/useTelemetry";
import { AppHeader } from "@/components/AppHeader";
import { TelemetryBar } from "@/components/TelemetryBar";
import { ServiceCard } from "@/components/ServiceCard";
import { OpticalCard } from "@/components/OpticalCard";
import { AdminLoginModal } from "@/components/AdminLoginModal";
import { StatusLevel } from "@/components/StatusBadge";

export interface ServiceStateOverride {
  status?: StatusLevel;
  imageDownloaded?: boolean;
  reassuranceMessage?: string;
  isRestarting?: boolean;
  pullProgress?: { percent: number; status?: string };
}

export interface HomePageProps {
  apiClientOverride?: SovereignApiClient;
  routerOverride?: { replace: (url: string) => void };
  initialTelemetry?: TelemetryUpdate | null;
  eventSourceFactory?: (url: string) => EventSource;
  initialLanguage?: Language;
  initialAuthenticated?: boolean;
  initialReady?: boolean;
  initialServices?: Record<string, ServiceStateOverride>;
  initialPendingAction?: string | null;
  initialActiveRollbackService?: string | null;
  initialRollbackSuccessMessage?: string | null;
  initialRevisionsMap?: Record<string, { currentVersion?: string; previousVersion?: string; snapshotTimestamp?: string }>;
  initialAIStatus?: AIStatusResponse | null;
  initialOvernightUpdateNotice?: { status: string; version?: string; message?: string } | null;
}

export function HomeScreen(props: HomePageProps) {
  if (props.routerOverride) {
    return <HomeScreenContent {...props} router={props.routerOverride} />;
  }
  return <HomeScreenWithRouter {...props} />;
}

function HomeScreenWithRouter(props: HomePageProps) {
  const router = useRouter();
  return <HomeScreenContent {...props} router={router} />;
}

export async function checkBootAndSetup(
  client: SovereignApiClient,
  router?: { replace: (url: string) => void }
): Promise<boolean> {
  try {
    const status = await client.getBootStatus();
    if (status.mode !== "operational") {
      router?.replace("/boot");
      return false;
    }

    const setup = await client.getSetupStatus();
    if (!setup.is_configured) {
      router?.replace("/setup");
      return false;
    }

    return true;
  } catch {
    router?.replace("/boot");
    return false;
  }
}

export { mapServiceStatus };

export function applyServiceHealthUpdate(
  prev: Record<string, ServiceStateOverride>,
  evt: ServiceHealthChangedEvent
): Record<string, ServiceStateOverride> {
  if (!evt?.service_id) return prev;
  const cardId = serviceIdMap[evt.service_id];
  if (!cardId) return prev;

  const mappedStatus = mapServiceStatus(evt.status, evt.health);
  const reassuranceMsg =
    mappedStatus === "degraded" || mappedStatus === "error"
      ? evt.detail
      : undefined;

  return {
    ...prev,
    [cardId]: {
      ...prev[cardId],
      status: mappedStatus,
      isRestarting:
        mappedStatus === "starting" ? prev[cardId]?.isRestarting : false,
      pullProgress:
        mappedStatus === "starting" ? prev[cardId]?.pullProgress : undefined,
      reassuranceMessage: reassuranceMsg,
    },
  };
}

function HomeScreenContent({
  apiClientOverride,
  router,
  initialTelemetry = null,
  eventSourceFactory,
  initialLanguage,
  initialAuthenticated = false,
  initialReady = false,
  initialServices = {},
  initialPendingAction = null,
  initialActiveRollbackService = null,
  initialRollbackSuccessMessage = null,
  initialRevisionsMap = {},
  initialAIStatus = null,
  initialOvernightUpdateNotice = null,
}: HomePageProps & { router?: { replace: (url: string) => void } }) {
  const client = apiClientOverride ?? defaultApiClient;
  const [isReady, setIsReady] = useState(initialReady);
  const explicitLang = normalizeLanguageTag(initialLanguage);
  const [language, setLanguage] = useState<Language>(explicitLang ?? "en");
  const t = translations[language];

  useEffect(() => {
    if (explicitLang) return;
    const detected = getInitialLanguage();
    if (detected !== language) {
      setLanguage(detected);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [explicitLang]);
  const [isAuthenticated, setIsAuthenticated] = useState(initialAuthenticated);
  const [isLoginModalOpen, setIsLoginModalOpen] = useState(Boolean(initialPendingAction));
  const [pendingAction, setPendingAction] = useState<string | null>(initialPendingAction);
  const [activeRollbackService, setActiveRollbackService] = useState<string | null>(initialActiveRollbackService);
  const [revisionsMap, setRevisionsMap] = useState<
    Record<string, { currentVersion?: string; previousVersion?: string; snapshotTimestamp?: string }>
  >(initialRevisionsMap || {});
  const [isRollingBack, setIsRollingBack] = useState(false);
  const [rollbackSuccessMessage, setRollbackSuccessMessage] = useState<string | null>(initialRollbackSuccessMessage);
  const [overnightUpdateNotice, setOvernightUpdateNotice] = useState<{
    status: string;
    version?: string;
    message?: string;
  } | null>(initialOvernightUpdateNotice || null);
  const rollbackToastTimerRef = useRef<NodeJS.Timeout | null>(null);
  const problemDetailsRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    return () => {
      if (rollbackToastTimerRef.current) {
        clearTimeout(rollbackToastTimerRef.current);
      }
    };
  }, []);
  const [serviceStates, setServiceStates] = useState<
    Record<string, ServiceStateOverride>
  >(initialServices);
  const [servicesLoaded, setServicesLoaded] = useState<boolean>(
    Object.keys(initialServices).length > 0
  );
  const [aiStatus, setAIStatus] = useState<AIStatusResponse | null>(initialAIStatus);
  const [opticalStatus, setOpticalStatus] = useState<OpticalStatusResponse | null>(null);
  const [isEjectingOptical, setIsEjectingOptical] = useState(false);
  const [chatUrl, setChatUrl] = useState<string>("/chat/");

  useEffect(() => {
    if (typeof window !== "undefined" && window.location?.hostname) {
      const host = window.location.hostname;
      const formattedHost = host.includes(":") && !host.startsWith("[") ? `[${host}]` : host;
      setChatUrl(`http://${formattedHost}:3001/`);
    }
  }, []);
  const [restartError, setRestartError] = useState<{
    title: string;
    detail: string;
  } | null>(null);

  const handleLanguageChange = useCallback((lang: Language) => {
    setLanguage(lang);
    persistLanguage(lang);
  }, []);

  // SSE event handlers for service lifecycle and health changes
  const handleServiceHealthChanged = useCallback(
    (evt: ServiceHealthChangedEvent) => {
      setServiceStates((prev) => applyServiceHealthUpdate(prev, evt));
    },
    []
  );

  const handleServicePullProgress = useCallback((evt: ServicePullProgressEvent) => {
    if (!evt?.service_id) return;
    const cardId = serviceIdMap[evt.service_id];
    if (!cardId) return;

    setServiceStates((prev) => ({
      ...prev,
      [cardId]: {
        ...prev[cardId],
        status: "starting",
        pullProgress: {
          percent: evt.progress_percent ?? 0,
          status: evt.status,
        },
      },
    }));
  }, []);

  const handleServiceError = useCallback((evt: ServiceErrorEvent) => {
    if (!evt?.service_id) return;
    const cardId = serviceIdMap[evt.service_id];
    if (!cardId) return;

    setServiceStates((prev) => ({
      ...prev,
      [cardId]: {
        ...prev[cardId],
        status: "error",
        reassuranceMessage: evt.message,
        isRestarting: false,
        pullProgress: undefined,
      },
    }));
  }, []);

  const handleDMSMailboxStatus = useCallback(
    (evt: DMSMailboxStatusEvent) => {
      if (!evt) return;
      if (!evt.connected) {
        setServiceStates((prev) => ({
          ...prev,
          dms: {
            ...prev.dms,
            status: "degraded",
            reassuranceMessage:
              evt.last_error && evt.last_error.includes("check your email password")
                ? evt.last_error
                : t.dmsMailboxDisconnectedReassurance,
          },
        }));
      } else {
        setServiceStates((prev) => ({
          ...prev,
          dms: {
            ...prev.dms,
            status: prev.dms?.status === "degraded" ? "healthy" : prev.dms?.status,
            reassuranceMessage: undefined,
          },
        }));
      }
    },
    [t.dmsMailboxDisconnectedReassurance]
  );

  // Subscribe to real-time SSE telemetry & service lifecycle streams
  const { telemetry } = useTelemetry({
    client,
    initialTelemetry,
    eventSourceFactory,
    onServiceHealthChanged: handleServiceHealthChanged,
    onServiceStatusChanged: handleServiceHealthChanged,
    onServicePullProgress: handleServicePullProgress,
    onServiceError: handleServiceError,
    onDMSMailboxStatus: handleDMSMailboxStatus,
  });

  // Verify boot status and setup state on initial mount
  useEffect(() => {
    let isMounted = true;

    void checkBootAndSetup(client, router).then((ready) => {
      if (isMounted && ready) {
        setIsReady(true);
      }
    });

    // Check if session is already active
    void client
      .getSession()
      .then((res) => {
        if (isMounted && res.authenticated) {
          setIsAuthenticated(true);
        }
      })
      .catch(() => {
        // Unauthenticated LAN caller is completely valid
      });

    // Attempt to load current service statuses
    void client
      .getServices()
      .then((res) => {
        if (!isMounted || !res?.services) return;
        const rank: Partial<Record<StatusLevel, number>> = {
          error: 5,
          degraded: 4,
          starting: 3,
          healthy: 2,
          stopped: 1,
        };
        const updates: Record<string, ServiceStateOverride> = {};
        const downloadedByCard: Record<string, boolean> = {};
        for (const s of res.services) {
          const cardId = serviceIdMap[s.id];
          if (!cardId) continue;
          const status = mapServiceStatus(s.status, s.health);
          const existing = updates[cardId]?.status;
          const prevDownloaded = downloadedByCard[cardId] ?? true;
          downloadedByCard[cardId] = prevDownloaded && Boolean(s.image_downloaded);
          if (!existing || (rank[status] || 0) > (rank[existing] || 0)) {
            updates[cardId] = {
              status,
              imageDownloaded: downloadedByCard[cardId],
              reassuranceMessage: s.reassurance_message || updates[cardId]?.reassuranceMessage,
            };
          } else {
            updates[cardId] = {
              ...updates[cardId],
              imageDownloaded: downloadedByCard[cardId],
              reassuranceMessage: s.reassurance_message || updates[cardId]?.reassuranceMessage,
            };
          }
        }
        setServiceStates((prev) => ({ ...prev, ...updates }));
        setServicesLoaded(true);
      })
      .catch(() => {
        if (isMounted) setServicesLoaded(true);
      });

    // Attempt to load AI status for CPU-optimized mode and warming up states
    void client
      .getAIStatus()
      .then((status) => {
        if (isMounted && status) {
          setAIStatus(status);
        }
      })
      .catch(() => {
        // Fallback to default
      });

    // Check overnight update outcome
    void client
      .getBootStatus()
      .then((status) => {
        if (!isMounted || !status) return;
        if (
          (status.last_update_status === "updated" || status.last_update_status === "postponed") &&
          !status.last_update_dismissed
        ) {
          setOvernightUpdateNotice({
            status: status.last_update_status,
            version: status.last_update_version,
            message: status.last_update_message,
          });
        }
      })
      .catch(() => {});

    // Check optical drive / ripper add-on status (non-fatal if unavailable)
    const loadOptical = () => {
      if (typeof client.getOpticalStatus !== "function") return;
      void client
        .getOpticalStatus()
        .then((st) => {
          if (isMounted && st) {
            setOpticalStatus(st);
          }
        })
        .catch(() => {});
    };
    loadOptical();
    const opticalTimer = setInterval(loadOptical, 10000);

    return () => {
      isMounted = false;
      clearInterval(opticalTimer);
    };
  }, [client, router]);

  const executeRestart = useCallback(
    async (serviceId: string) => {
      const backendId = lifecycleServiceMap[serviceId] || serviceId;
      const previousState = serviceStates[serviceId];
      setServiceStates((prev) => ({
        ...prev,
        [serviceId]: {
          ...prev[serviceId],
          status: "starting",
          isRestarting: true,
        },
      }));

      try {
        if (previousState?.status === "stopped") {
          await client.activateService(backendId);
        } else {
          await client.restartService(backendId);
        }
      } catch (err: unknown) {
        if (
          err instanceof ProblemDetailsError &&
          previousState?.status !== "stopped" &&
          `${err.title || ""} ${err.detail || ""}`.toLowerCase().includes("inactive")
        ) {
          try {
            await client.activateService(backendId);
            return;
          } catch (activateErr: unknown) {
            err = activateErr;
          }
        }
        let title = t.restartFailed;
        let detail = t.restartFailedDetail;
        if (err instanceof ProblemDetailsError) {
          title = err.title || title;
          detail = err.detail || detail;
        } else if (err instanceof Error) {
          detail = err.message;
        }
        setRestartError({ title, detail });
        setServiceStates((prev) => ({
          ...prev,
          [serviceId]: {
            ...prev[serviceId],
            status: previousState?.status || "error",
            isRestarting: false,
          },
        }));
      }
    },
    [client, serviceStates, t.restartFailed]
  );

  const handleRestart = useCallback(
    async (serviceId: string) => {
      if (!isAuthenticated) {
        setPendingAction(`restart:${serviceId}`);
        setIsLoginModalOpen(true);
        return;
      }
      await executeRestart(serviceId);
    },
    [isAuthenticated, executeRestart]
  );

  useEffect(() => {
    if (!activeRollbackService) return;
    const backendId = backendServiceMap[activeRollbackService] || activeRollbackService;
    void client
      .getRevisions()
      .then((res) => {
        if (!res?.revisions) return;
        const matching = res.revisions.find(
          (r) => (r.service_id === backendId || r.service_id === activeRollbackService) && r.service_id !== ""
        );
        if (matching) {
          setRevisionsMap((prev) => ({
            ...prev,
            [activeRollbackService]: {
              currentVersion: matching.new_image || undefined,
              previousVersion: matching.old_image || undefined,
              snapshotTimestamp: matching.created_at || undefined,
            },
          }));
        }
      })
      .catch(() => {
        // Fallback gracefully
      });
  }, [activeRollbackService, client]);

  const handleRollback = useCallback(
    async (serviceId: string) => {
      const backendId = backendServiceMap[serviceId] || serviceId;
      setIsRollingBack(true);
      try {
        const res = await client.rollbackService(backendId);
        setActiveRollbackService(null);
        setServiceStates((prev) => ({
          ...prev,
          [serviceId]: {
            ...prev[serviceId],
            status: mapServiceStatus(res?.status, res?.health),
            reassuranceMessage: undefined,
            isRestarting: false,
          },
        }));
        setRollbackSuccessMessage(t.rollbackSuccess);
        if (rollbackToastTimerRef.current) {
          clearTimeout(rollbackToastTimerRef.current);
        }
        rollbackToastTimerRef.current = setTimeout(() => setRollbackSuccessMessage(null), 4000);
      } catch (err: unknown) {
        let title = t.rollbackFailed;
        let detail = t.rollbackFailedDetail;
        if (err instanceof ProblemDetailsError) {
          title = err.title || title;
          detail = err.detail || detail;
        } else if (err instanceof Error) {
          detail = err.message;
        }
        setRestartError({ title, detail });
      } finally {
        setIsRollingBack(false);
      }
    },
    [client, t.rollbackSuccess, t.rollbackFailed]
  );

  const handleSettingsClick = useCallback(() => {
    if (isAuthenticated) {
      router?.replace("/settings");
    } else {
      setPendingAction("settings");
      setIsLoginModalOpen(true);
    }
  }, [isAuthenticated, router]);

  const handleRequireAdmin = useCallback((actionName: string) => {
    setPendingAction(actionName);
    setIsLoginModalOpen(true);
  }, []);

  const handleLoginSuccess = useCallback(() => {
    setIsAuthenticated(true);
    setIsLoginModalOpen(false);

    if (pendingAction === "settings") {
      setPendingAction(null);
      router?.replace("/settings");
    } else if (pendingAction?.startsWith("restart:")) {
      const serviceId = pendingAction.slice("restart:".length);
      setPendingAction(null);
      void executeRestart(serviceId);
    } else if (pendingAction?.startsWith("rollback:")) {
      const serviceId = pendingAction.slice("rollback:".length);
      setPendingAction(null);
      setActiveRollbackService(serviceId);
    } else if (pendingAction === "restart") {
      setPendingAction(null);
      void executeRestart("video");
    } else if (pendingAction === "rollback") {
      setPendingAction(null);
      setActiveRollbackService("video");
    } else {
      setPendingAction(null);
    }
  }, [pendingAction, router, executeRestart]);

  const handleOpticalEject = useCallback(async () => {
    if (!isAuthenticated) {
      setPendingAction("settings");
      setIsLoginModalOpen(true);
      return;
    }
    setIsEjectingOptical(true);
    try {
      await client.ejectOpticalDrive();
      const updated = await client.getOpticalStatus().catch(() => null);
      if (updated) {
        setOpticalStatus(updated);
      }
    } catch (err: unknown) {
      let title = t.operationFailed;
      let detail = t.operationFailed;
      if (err instanceof ProblemDetailsError) {
        title = err.title || title;
        detail = err.detail || detail;
      }
      setRestartError({ title, detail });
    } finally {
      setIsEjectingOptical(false);
    }
  }, [client, isAuthenticated, t.operationFailed]);

  const handleDismissUpdate = useCallback(async () => {
    try {
      await client.dismissUpdateStatus();
    } catch {
      // Ignore network errors on dismiss
    }
    setOvernightUpdateNotice(null);
  }, [client]);

  useEffect(() => {
    if (!restartError) return;

    function handleClickOutside(event: MouseEvent) {
      if (
        problemDetailsRef.current &&
        !problemDetailsRef.current.contains(event.target as Node)
      ) {
        setRestartError(null);
      }
    }

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setRestartError(null);
      }
    }

    document.addEventListener("mousedown", handleClickOutside);
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, [restartError]);

  if (!isReady) {
    return null;
  }

  // Aggregate health derived from telemetry or default to operational
  const rawStatus = telemetry?.overall_status ?? "operational";
  let aggregateStatus: StatusLevel = "operational";
  if (rawStatus === "degraded") {
    aggregateStatus = "degraded";
  } else if (rawStatus === "error") {
    aggregateStatus = "error";
  }

  // Determine individual service states based on subsystem telemetry and live SSE state
  const nasIsDegraded =
    telemetry?.nas_status === "degraded" ||
    telemetry?.nas_status === "disconnected";

  const fallbackBootStatus: StatusLevel = servicesLoaded
    ? nasIsDegraded
      ? "degraded"
      : "healthy"
    : "starting";

  const dmsStatus = (serviceStates.dms?.status ?? (servicesLoaded ? "healthy" : "starting")) as StatusLevel;
  const dmsDescriptor =
    dmsStatus === "degraded"
      ? t.dmsDescDisconnected
      : dmsStatus === "stopped" || dmsStatus === "inactive"
      ? serviceStates.dms?.imageDownloaded === false
        ? t.notInstalled
        : t.dmsDescInactive
      : dmsStatus === "starting"
      ? t.checkingStatus
      : t.dmsDesc;

  const services = [
    {
      id: "video",
      name: t.videoTitle,
      techSubtitle: t.videoSubtitle,
      icon: "🎬",
      status: (serviceStates.video?.status ?? fallbackBootStatus) as StatusLevel,
      metric: t.videoMetric,
      secondaryDescriptor: t.videoDesc,
      actionUrl: "/media/web/",
      actionLabel: t.videoAction,
      isRestarting: Boolean(serviceStates.video?.isRestarting),
      imageDownloaded: serviceStates.video?.imageDownloaded,
      pullProgress: serviceStates.video?.pullProgress,
      reassuranceMessage: serviceStates.video?.reassuranceMessage,
    },
    {
      id: "audio",
      name: t.audioTitle,
      techSubtitle: t.audioSubtitle,
      icon: "🎵",
      status: (serviceStates.audio?.status ?? fallbackBootStatus) as StatusLevel,
      metric: t.audioMetric,
      secondaryDescriptor: t.audioDesc,
      actionUrl: "/music/",
      actionLabel: t.audioAction,
      isRestarting: Boolean(serviceStates.audio?.isRestarting),
      imageDownloaded: serviceStates.audio?.imageDownloaded,
      pullProgress: serviceStates.audio?.pullProgress,
      reassuranceMessage: serviceStates.audio?.reassuranceMessage,
    },
    {
      id: "dms",
      name: t.dmsTitle,
      techSubtitle: t.dmsSubtitle,
      icon: "📑",
      status: dmsStatus,
      metric: t.dmsMetric,
      secondaryDescriptor: dmsDescriptor,
      actionUrl: "/docs/",
      actionLabel: t.dmsAction,
      isRestarting: Boolean(serviceStates.dms?.isRestarting),
      imageDownloaded: serviceStates.dms?.imageDownloaded,
      pullProgress: serviceStates.dms?.pullProgress,
      reassuranceMessage:
        serviceStates.dms?.reassuranceMessage ||
        (serviceStates.dms?.status === "degraded"
          ? t.dmsMailboxDisconnectedReassurance
          : undefined),
    },
    {
      id: "ai",
      name: t.aiTitle,
      techSubtitle: t.aiSubtitle,
      icon: "⚡",
      status: (serviceStates.ai?.status ?? (aiStatus?.state === "warming_up" || !servicesLoaded ? "starting" : "healthy")) as StatusLevel,
      metric: t.aiMetric,
      secondaryDescriptor: aiStatus?.cpu_optimized
        ? t.aiCpuOptimized
        : t.aiDesc,
      actionUrl: chatUrl,
      actionLabel: t.aiAction,
      isRestarting: Boolean(serviceStates.ai?.isRestarting),
      imageDownloaded: serviceStates.ai?.imageDownloaded,
      pullProgress: serviceStates.ai?.pullProgress,
      reassuranceMessage:
        serviceStates.ai?.reassuranceMessage ||
        (aiStatus?.state === "warming_up"
          ? (t.aiWarmingUpReassurance || aiStatus.reassurance_message)
          : undefined),
    },
  ];

  // Keep all services visible on the dashboard so users can install or start any module later.
  const visibleServices = services;

  return (
    <div className="flex min-h-screen flex-col bg-[#F8F9FA] text-[#0F172A] lg:h-screen lg:overflow-hidden">
      {/* Persistent 64px Header */}
      <AppHeader
        currentLanguage={language}
        onLanguageChange={handleLanguageChange}
        aggregateStatus={aggregateStatus}
        onSettingsClick={handleSettingsClick}
        updateChannel={telemetry?.update_channel || "stable"}
      />

      {/* Main Single-Viewport / Scrollable Service Grid Container */}
      <main className="flex-1 overflow-y-auto px-4 py-6 sm:px-8 sm:py-8 pb-20 lg:pb-20">
        <div className="mx-auto max-w-[1440px]">
          {/* Overnight Update Outcome Banner */}
          {overnightUpdateNotice && (
            <div
              data-testid="overnight-update-banner"
              className={`mb-6 rounded-xl border p-4 text-xs shadow-xs flex items-center justify-between ${
                overnightUpdateNotice.status === "updated"
                  ? "border-emerald-200 bg-emerald-50 text-emerald-950"
                  : "border-amber-200 bg-amber-50 text-amber-950"
              }`}
              role="status"
            >
              <div className="flex items-center gap-2.5">
                <span className="text-base" aria-hidden="true">
                  {overnightUpdateNotice.status === "updated" ? "🎉" : "🛡️"}
                </span>
                <span className="font-medium">
                  {overnightUpdateNotice.message ||
                    (overnightUpdateNotice.status === "updated"
                      ? `Sovereign updated to ${overnightUpdateNotice.version || "latest release"} overnight`
                      : "Update postponed: automatic safety check prevented an issue. All data remains secure.")}
                </span>
              </div>
              <button
                type="button"
                onClick={handleDismissUpdate}
                data-testid="dismiss-update-btn"
                className="min-h-[44px] min-w-[44px] flex items-center justify-center rounded-lg text-slate-500 hover:text-slate-800 hover:bg-black/5 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-600"
                aria-label={t.close}
              >
                ✕
              </button>
            </div>
          )}

          {/* Services Grid (Single-col mobile, 2-col tablet, 4-col desktop) */}
          <section aria-label={t.ariaServicesOverview}>
            <div className="mb-4 flex items-center justify-end">
              <button
                type="button"
                onClick={() => {
                  if (isAuthenticated) {
                    router?.replace("/settings?tab=services");
                  } else {
                    setPendingAction("settings");
                    setIsLoginModalOpen(true);
                  }
                }}
                className="min-h-[44px] inline-flex items-center gap-1.5 rounded-lg border border-[#E2E8F0] bg-white px-3.5 text-xs font-medium text-[#334155] hover:bg-[#F1F5F9] transition-colors cursor-pointer focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none"
                data-testid="manage-services-link"
              >
                <span aria-hidden="true">⚙️</span>
                <span>{t.manageServices}</span>
              </button>
            </div>
            <div
              className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 sm:gap-6"
              data-testid="services-grid"
            >
              {visibleServices.map((svc) => (
                <ServiceCard
                  key={svc.id}
                  id={svc.id}
                  name={svc.name}
                  techSubtitle={svc.techSubtitle}
                  icon={svc.icon}
                  status={svc.status}
                  metric={svc.metric}
                  secondaryDescriptor={svc.secondaryDescriptor}
                  actionUrl={svc.actionUrl}
                  actionLabel={svc.actionLabel}
                  currentLanguage={language}
                  onRequireAdmin={handleRequireAdmin}
                  isAuthenticated={isAuthenticated}
                  onRestart={handleRestart}
                  onStart={handleRestart}
                  onRollback={handleRollback}
                  imageDownloaded={svc.imageDownloaded}
                  isRollbackOpen={activeRollbackService === svc.id}
                  onRollbackOpen={(id) => setActiveRollbackService(id)}
                  onRollbackClose={() => setActiveRollbackService(null)}
                  isRestarting={svc.isRestarting}
                  pullProgress={svc.pullProgress}
                  reassuranceMessage={svc.reassuranceMessage}
                  currentVersion={revisionsMap[svc.id]?.currentVersion}
                  previousVersion={revisionsMap[svc.id]?.previousVersion}
                  snapshotTimestamp={revisionsMap[svc.id]?.snapshotTimestamp}
                  isRollingBack={isRollingBack && activeRollbackService === svc.id}
                />
              ))}
            </div>
          </section>

          {/* Optional Disc Ripper Add-on Status Card */}
          <OpticalCard
            status={opticalStatus}
            currentLanguage={language}
            isEjecting={isEjectingOptical}
            onEject={handleOpticalEject}
            onOpenSettings={() => {
              if (isAuthenticated) {
                router?.replace("/settings?tab=services");
              } else {
                setPendingAction("settings");
                setIsLoginModalOpen(true);
              }
            }}
          />
        </div>
      </main>

      {/* Rollback Success Toast Notification */}
      {rollbackSuccessMessage && (
        <div
          role="status"
          aria-live="polite"
          className="fixed bottom-20 right-6 z-40 flex items-center gap-2.5 rounded-xl border border-emerald-200 bg-white px-4 py-3 text-sm text-emerald-900 shadow-xl animate-in fade-in slide-in-from-bottom-2"
          data-testid="rollback-success-toast"
        >
          <span className="text-base" aria-hidden="true">
            ✅
          </span>
          <span className="font-medium">{rollbackSuccessMessage}</span>
          <button
            type="button"
            onClick={() => setRollbackSuccessMessage(null)}
            className="ml-2 text-xs text-slate-400 hover:text-slate-600"
            aria-label={t.close}
          >
            ✕
          </button>
        </div>
      )}

      {/* Pinned 56px Telemetry Bar */}
      <TelemetryBar telemetry={telemetry} currentLanguage={language} />

      {/* Accessible Administrator Login Modal */}
      <AdminLoginModal
        isOpen={isLoginModalOpen}
        onClose={() => {
          setIsLoginModalOpen(false);
          setPendingAction(null);
        }}
        onSuccess={handleLoginSuccess}
        apiClient={client}
        currentLanguage={language}
      />

      {/* RFC 7807 Problem Details Modal on Restart Failure */}
      {restartError && (
        <div
          role="alertdialog"
          aria-modal="true"
          aria-labelledby="restart-error-title"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
          data-testid="problem-details-modal"
        >
          <div
            ref={problemDetailsRef}
            className="w-full max-w-md rounded-xl border border-red-200 bg-white p-6 shadow-xl text-[#0F172A]"
          >
            <div className="flex items-center gap-3">
              <span className="text-2xl text-red-600" aria-hidden="true">
                ⚠️
              </span>
              <h3
                id="restart-error-title"
                className="text-base font-semibold text-[#0F172A]"
              >
                {restartError.title}
              </h3>
            </div>
            <p className="mt-3 text-xs sm:text-sm text-[#475569] leading-relaxed">
              {restartError.detail}
            </p>
            <div className="mt-6 flex justify-end">
              <button
                type="button"
                onClick={() => setRestartError(null)}
                className="h-11 rounded-lg bg-[#0F172A] px-4 text-xs font-medium text-white hover:bg-[#1E293B] focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:outline-none cursor-pointer"
                data-testid="close-problem-details"
              >
                {t.close}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default function HomePage() {
  return <HomeScreen />;
}

