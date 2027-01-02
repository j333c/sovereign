import { describe, it } from "node:test";
import assert from "node:assert/strict";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import SettingsPage, {
  formatBytes,
  formatSpeed,
  formatDuration,
  resolveSettingsTab,
  formatStorage507Warning,
  executeDestructiveAction,
} from "./page";
import { AISettingsTab, isSliderValueKey, formatIsoDate } from "@/components/settings/AISettingsTab";
import { ServicesSettingsTab, resolveServiceRowStatus } from "@/components/settings/ServicesSettingsTab";
import { StorageSettingsTab } from "@/components/settings/StorageSettingsTab";
import { DestructiveModal } from "@/components/DestructiveModal";
import { AdminLoginModal } from "@/components/AdminLoginModal";
import { BACKEND_SERVICE_MAP, LIFECYCLE_SERVICE_MAP } from "@/lib/service-status";
import { translations, Language } from "@/lib/i18n";
import {
  SovereignApiClient,
  AISettingsResponse,
  AIModelsResponse,
  AIModelDownloadProgress,
  AIInferenceLogsResponse,
  ProblemDetailsError,
} from "@/lib/api";

function renderComponent<T>(fn: (props: T) => React.ReactNode, props: T): any {
  let result: any = null;
  function Wrapper() {
    result = fn(props);
    return null;
  }
  renderToStaticMarkup(React.createElement(Wrapper));
  return result;
}

function findByTestId(node: any, testId: string): any {
  if (!node) return null;
  if (node.props?.["data-testid"] === testId) return node;
  if (typeof node.type === "function") {
    try {
      const rendered = renderComponent(node.type, node.props);
      const found = findByTestId(rendered, testId);
      if (found) return found;
    } catch {
      // not a functional component
    }
  }
  if (node.props?.children) {
    const children = Array.isArray(node.props.children)
      ? node.props.children
      : [node.props.children];
    for (const child of children) {
      const found = findByTestId(child, testId);
      if (found) return found;
    }
  }
  return null;
}

const defaultSettings: AISettingsResponse = {
  active_model: "qwen2.5-7b.gguf",
  gpu_layers: 33,
  context_length: 4096,
  idle_timeout_seconds: 300,
  flash_attention: true,
  tokens_per_sec: 24.5,
  vram_usage_bytes: 4800000000,
  ram_usage_bytes: 1200000000,
  has_gpu: true,
};

const defaultModels: AIModelsResponse = {
  active_model: "qwen2.5-7b.gguf",
  models: [
    {
      filename: "qwen2.5-7b.gguf",
      name: "Qwen 2.5 7B",
      path: "/data/models/qwen2.5-7b.gguf",
      size_bytes: 4700000000,
      modified_at: "2026-10-15T12:00:00Z",
      is_active: true,
      valid: true,
      ram_usage_bytes: 1200000000,
      vram_usage_bytes: 4800000000,
      tokens_per_sec: 24.5,
      flash_attention: true,
      header: {
        magic: "GGUF",
        version: 3,
        tensor_count: 338,
        metadata_kv_count: 28,
      },
    },
    {
      filename: "llama-3.2-3b.gguf",
      name: "Llama 3.2 3B",
      path: "/data/models/llama-3.2-3b.gguf",
      size_bytes: 2000000000,
      modified_at: "2026-10-14T10:00:00Z",
      is_active: false,
      valid: true,
      ram_usage_bytes: 800000000,
      vram_usage_bytes: 2000000000,
      tokens_per_sec: 45.0,
      flash_attention: true,
    },
  ],
};

const defaultDownloads: AIModelDownloadProgress[] = [
  {
    id: "dl-123",
    url: "https://huggingface.co/mistralai/Mistral-7B-Instruct-v0.3-GGUF/resolve/main/mistral-7b.gguf",
    filename: "mistral-7b.gguf",
    total_bytes: 4500000000,
    bytes_downloaded: 2250000000,
    percent: 50,
    status: "downloading",
    speed_bytes_per_sec: 15000000,
    eta_seconds: 150,
    created_at: "2026-10-16T12:00:00Z",
  },
];

const defaultLogs: AIInferenceLogsResponse = {
  logs: [
    {
      timestamp: "2026-10-16T14:30:00Z",
      level: "INFO",
      component: "ai-engine",
      message: "Generated 128 tokens in 1250ms",
      tokens_generated: 128,
      duration_ms: 1250,
      tokens_per_sec: 28.4,
    },
    {
      timestamp: "2026-10-16T14:32:00Z",
      level: "ERROR",
      component: "ai-engine",
      message: "Context length exceeded",
    },
  ],
};

function createMockApiClient(overrides?: Partial<SovereignApiClient>): SovereignApiClient {
  const mockClient = {
    getAISettings: async () => defaultSettings,
    getAIModels: async () => defaultModels,
    getAIModelDownloads: async () => ({ downloads: defaultDownloads }),
    getAIInferenceLogs: async () => defaultLogs,
    setActiveAIModel: async (filename: string) => ({
      status: "ok",
      active_model: filename,
    }),
    deleteAIModel: async () => ({ status: "ok", deleted: "test.gguf" }),
    updateAISettings: async (req: any) => ({ ...defaultSettings, ...req }),
    reloadAIEngine: async () => ({ status: "reloaded", message: "AI engine reloaded" }),
    downloadAIModel: async () => defaultDownloads[0],
    cancelAIModelDownload: async () => ({ status: "cancelled", id: "dl-123" }),
    rollbackService: async (id: string) => ({ status: "running", health: "healthy" }),
    getRevisions: async () => ({
      revisions: [
        {
          id: 1,
          service_id: "jellyfin",
          old_image: "jellyfin:10.8.13",
          new_image: "jellyfin:12.3.0",
          created_at: "2026-10-17T03:00:00Z",
        },
      ],
    }),
    getDisks: async () => ({
      disks: [
        {
          name: "sda",
          path: "/dev/sda",
          model: "Samsung SSD 870",
          size_bytes: 1000204886016,
          type: "ssd",
          rotational: false,
          mounted: true,
          is_system: true,
        },
      ],
    }),
    getStorageStatus: async () => ({
      status: "ok",
      pool_type: "local",
      mount_point: "/data",
      total_bytes: 1000204886016,
      used_bytes: 150081429227,
      available_bytes: 850123456789,
    }),
    testNAS: async () => ({ success: true, message: "NAS connection verified" }),
    mountNAS: async () => ({ success: true, message: "NAS mounted" }),
    rebootSystem: async () => ({ status: "rebooting", message: "Rebooting" }),
    factoryReset: async () => ({ status: "resetting", message: "Resetting" }),
    deactivateService: async () => ({ id: "video", name: "Jellyfin", status: "inactive" as any, health: "unknown" as any, icon: "🎬", category: "video", endpoints: [], compose_file: "" }),
    getSession: async () => ({ status: "ok", session: { username: "admin", expires_at: "2026-10-18T00:00:00Z" } }),
    ...overrides,
  } as unknown as SovereignApiClient;

  return mockClient;
}

describe("SettingsPage & AI Administration Interface", () => {
  it("formats bytes, speed, and duration correctly", () => {
    assert.equal(formatBytes(0), "0 B");
    assert.equal(formatBytes(1024), "1 KB");
    assert.equal(formatBytes(1048576), "1 MB");
    assert.equal(formatBytes(4700000000), "4.4 GB");

    assert.equal(formatSpeed(0), "0 B/s");
    assert.equal(formatSpeed(15000000), "14.3 MB/s");

    assert.equal(formatDuration(0), "0s");
    assert.equal(formatDuration(45), "45s");
    assert.equal(formatDuration(150), "2m 30s");
    assert.equal(formatDuration(3600), "60m 0s");
  });

  it("renders SettingsPage layout with header and sidebar navigation tabs", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="en"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    assert.ok(html.includes("Back to Dashboard"), "renders Back to Dashboard link");
    assert.ok(html.includes("Services &amp; Add-ons") || html.includes("Services & Add-ons"), "renders Services tab");
    assert.ok(html.includes("AI Backend &amp; Models") || html.includes("AI Backend & Models"), "renders AI Backend tab");
    assert.ok(html.includes("Smart Hardware Sharing"), "renders Hardware Sharing tab");
    assert.ok(html.includes("System &amp; Hardware") || html.includes("System & Hardware"), "renders System tab");

    // Touch targets and focus visible rings
    assert.ok(html.includes("min-h-[44px]"), "ensures 44px minimum touch target height");
    assert.ok(html.includes("focus-visible:ring-2"), "has visible focus rings for keyboard navigation");
  });

  it("renders AI Inference Engine panel with header, badges, and active model card", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="en"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    assert.ok(html.includes("AI Inference Engine (llama.cpp)"), "renders AI engine section title");
    assert.ok(html.includes("FlashAttention Active"), "renders FlashAttention status pill");
    assert.ok(html.includes("Default Setup Active") || html.includes("CPU-Optimized Mode"), "renders default setup or cpu badge");
    assert.ok(html.includes("Active Model"), "renders Active Model card title");
    assert.ok(html.includes("RAM Footprint"), "renders RAM footprint metric");
    assert.ok(html.includes("VRAM Footprint"), "renders VRAM footprint metric");
    assert.ok(html.includes("Inference Speed"), "renders Inference Speed metric");
  });

  it("renders parameter tuning controls (Presets, Context Length, GPU Offload, Idle Surrender)", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="en"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    // Generation Intent Presets
    assert.ok(html.includes("Generation Intent Preset"), "renders Generation Intent Preset control");
    assert.ok(html.includes("Precise &amp; Factual") || html.includes("Precise & Factual"), "renders Precise preset");
    assert.ok(html.includes("Balanced Assistant"), "renders Balanced Assistant preset");
    assert.ok(html.includes("Creative Drafting"), "renders Creative Drafting preset");

    // Context Length buttons
    assert.ok(html.includes("Context Window Size"), "renders Context Window Size control");
    assert.ok(html.includes(">4096<"), "renders 4096 context pill");
    assert.ok(html.includes(">8192<"), "renders 8192 context pill");
    assert.ok(html.includes(">16384<"), "renders 16384 context pill");
    assert.ok(html.includes(">32768<"), "renders 32768 context pill");

    // Sliders
    assert.ok(html.includes("GPU Layer Offload (-ngl)"), "renders GPU layers slider");
    assert.ok(html.includes('id="gpu-layers-slider"'), "renders GPU layers range input");
    assert.ok(html.includes("Dynamic Idle Surrender Timeout"), "renders Idle surrender timeout slider");
    assert.ok(html.includes('id="idle-timeout-slider"'), "renders Idle timeout range input");
  });

  it("renders Operational Action buttons (Reload Backend Engine, View Inference Logs)", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="en"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    assert.ok(html.includes("Reload Backend Engine"), "renders Reload Backend Engine button");
    assert.ok(html.includes("View Inference Logs"), "renders View Inference Logs button");
  });

  it("renders Installed Models table and Download Manager form", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="en"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    assert.ok(html.includes("Installed Models"), "renders Installed Models heading");
    assert.ok(html.includes("Model Name"), "renders Model Name column");
    assert.ok(html.includes("Download New Model"), "renders Download New Model heading");
    assert.ok(html.includes("Model Download URL (.gguf)"), "renders model URL input label");
    assert.ok(html.includes("Optional SHA-256 Checksum"), "renders SHA-256 input label");
    assert.ok(html.includes("Download Model"), "renders Download Model submit button");
  });

  it("renders accurately in German (de)", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="de"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    assert.ok(html.includes("Zurück zum Dashboard"), "renders German back link");
    assert.ok(html.includes("KI-Backend &amp; Modelle") || html.includes("KI-Backend & Modelle"), "renders German AI tab");
    assert.ok(html.includes("KI-Inferenz-Engine (llama.cpp)"), "renders German section title");
    assert.ok(html.includes("FlashAttention aktiv"), "renders German FlashAttention pill");
    assert.ok(html.includes("Aktives Modell"), "renders German Active Model title");
    assert.ok(html.includes("Inferenzgeschwindigkeit"), "renders German speed label");
    assert.ok(html.includes("Installierte Modelle"), "renders German installed models title");
    assert.ok(html.includes("Neues Modell herunterladen"), "renders German download title");
  });

  it("renders accurately in Spanish (es)", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="es"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    assert.ok(html.includes("Volver al panel"), "renders Spanish back link");
    assert.ok(html.includes("Backend de IA y modelos"), "renders Spanish AI tab");
    assert.ok(html.includes("Motor de inferencia de IA (llama.cpp)"), "renders Spanish section title");
    assert.ok(html.includes("FlashAttention activo"), "renders Spanish FlashAttention pill");
    assert.ok(html.includes("Modelo activo"), "renders Spanish Active Model title");
    assert.ok(html.includes("Descargar nuevo modelo"), "renders Spanish download title");
  });

  it("renders accurately in French (fr)", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mock}
        initialAuthenticated={true}
        initialLanguage="fr"
        initialTab="ai"
        initialAISettings={defaultSettings}
        initialModels={defaultModels.models}
        initialDownloads={defaultDownloads}
      />
    );

    assert.ok(html.includes("Retour au tableau de bord"), "renders French back link");
    assert.ok(html.includes("Moteur IA et modèles"), "renders French AI tab");
    assert.ok(html.includes("Moteur d&#x27;inférence IA (llama.cpp)") || html.includes("Moteur d'inférence IA"), "renders French section title");
    assert.ok(html.includes("FlashAttention actif"), "renders French FlashAttention pill");
    assert.ok(html.includes("Modèle actif"), "renders French Active Model title");
    assert.ok(html.includes("Télécharger un nouveau modèle"), "renders French download title");
  });

  it("renders other tabs (services, gpu, system) when selected", () => {
    const mock = createMockApiClient();

    const servicesHtml = renderToStaticMarkup(
      <SettingsPage apiClientOverride={mock} initialAuthenticated={true} initialLanguage="en" initialTab="services" />
    );
    assert.ok(servicesHtml.includes("Video Streaming (Jellyfin)"), "renders Video service row in services tab");
    assert.ok(servicesHtml.includes('data-testid="rollback-btn-video"'), "renders rollback button for video");
    assert.ok(servicesHtml.includes('data-testid="rollback-btn-audio"'), "renders rollback button for audio");
    assert.ok(servicesHtml.includes('data-testid="rollback-btn-dms"'), "renders rollback button for dms");
    assert.ok(servicesHtml.includes('data-testid="rollback-btn-ai"'), "renders rollback button for ai");
    assert.ok(servicesHtml.includes("Roll Back to Previous Version"), "renders rollback button label");

    const gpuHtml = renderToStaticMarkup(
      <SettingsPage apiClientOverride={mock} initialAuthenticated={true} initialLanguage="en" initialTab="gpu" />
    );
    assert.ok(gpuHtml.includes("Interactive AI (18h)"), "renders GPU arbitration schedule timeline");

    const systemHtml = renderToStaticMarkup(
      <SettingsPage apiClientOverride={mock} initialAuthenticated={true} initialLanguage="en" initialTab="system" />
    );
    assert.ok(systemHtml.includes("Daily Update Window"), "renders Daily Update Window in system tab");
  });

  it("executes service rollback workflow and handles RFC 7807 failure dialog in Settings tab", async () => {
    let rolledBackId = "";
    const mock = createMockApiClient({
      rollbackService: async (id: string) => {
        rolledBackId = id;
        return { status: "running", health: "healthy" } as any;
      },
    });

    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mock,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "services",
      initialRollbackServiceTarget: { id: "video", name: "Video Streaming", icon: "🎬" },
      initialRevisionsMap: {
        video: {
          currentVersion: "jellyfin:12.3.0",
          previousVersion: "jellyfin:10.8.13",
          snapshotTimestamp: "2026-10-17T03:00:00Z",
        },
      },
    });

    const rollbackBtn = findByTestId(tree, "rollback-btn-video");
    assert.ok(rollbackBtn, "Rollback button for video must exist");
    rollbackBtn.props.onClick();

    const modal = findByTestId(tree, "rollback-modal-video");
    assert.ok(modal, "Rollback modal for video must open");
    const confirmBtn = findByTestId(tree, "confirm-rollback-video");
    assert.ok(confirmBtn, "Confirm rollback button must exist in modal");
    await confirmBtn.props.onClick();
    assert.equal(rolledBackId, "jellyfin", "client.rollbackService must be called with jellyfin");

    // Failure path with ProblemDetailsError and RFC 7807 problem details modal
    const failingMock = createMockApiClient({
      rollbackService: async () => {
        throw new ProblemDetailsError({
          type: "https://sovereign.local/errors/rollback-failed",
          title: "Rollback Failed",
          status: 500,
          detail: "Container image jellyfin:10.8.13 failed health verification",
          instance: "/api/services/jellyfin/rollback",
        });
      },
    });

    const failingTree = renderComponent(SettingsPage, {
      apiClientOverride: failingMock,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "services",
      initialActionError: {
        title: "Rollback Failed",
        detail: "Container image jellyfin:10.8.13 failed health verification",
      },
    });

    const errorModal = findByTestId(failingTree, "problem-details-modal");
    assert.ok(errorModal, "RFC 7807 Problem Details dialog must be displayed on rollback error");
  });

  it("renders Storage & Pools tab with detected physical disks table and storage pool status card", () => {
    const mockClient = createMockApiClient();
    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mockClient,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "storage",
      initialDisks: [
        {
          name: "sda",
          path: "/dev/sda",
          model: "Samsung SSD 870",
          size_bytes: 1000204886016,
          type: "ssd",
          rotational: false,
          mounted: true,
          is_system: true,
        },
      ],
      initialStorageStatus: {
        status: "ok",
        pool_type: "local",
        mount_point: "/data",
        total_bytes: 1000204886016,
        used_bytes: 150081429227,
        available_bytes: 850123456789,
      },
    });

    const storagePanel = findByTestId(tree, "storage-settings-panel");
    assert.ok(storagePanel, "Storage settings panel must render when activeTab is storage");

    const poolCard = findByTestId(tree, "storage-pool-card");
    assert.ok(poolCard, "Storage pool card must render");

    const disksTable = findByTestId(tree, "detected-disks-table");
    assert.ok(disksTable, "Detected disks table must render");

    const nasCard = findByTestId(tree, "nas-config-card");
    assert.ok(nasCard, "External NAS configuration card must render");
  });

  it("handles NAS connection test and mount operations in Storage tab", () => {
    const mockClient = createMockApiClient();
    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mockClient,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "storage",
    });

    const testBtn = findByTestId(tree, "nas-test-btn");
    assert.ok(testBtn, "Test NAS button must exist");

    const mountBtn = findByTestId(tree, "nas-mount-btn");
    assert.ok(mountBtn, "Mount NAS button must exist");

    const hostInput = findByTestId(tree, "nas-host-input");
    assert.ok(hostInput, "NAS host input must exist");

    const shareInput = findByTestId(tree, "nas-share-input");
    assert.ok(shareInput, "NAS share input must exist");

    // Clicking test and mount buttons executes handlers without throwing
    testBtn.props.onClick();
    mountBtn.props.onClick();
  });

  it("renders Destructive Appliance Controls on System tab (reboot and factory-reset buttons)", () => {
    const mockClient = createMockApiClient();
    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mockClient,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "system",
    });

    const rebootBtn = findByTestId(tree, "reboot-appliance-btn");
    assert.ok(rebootBtn, "Reboot appliance button must render on System tab");

    const resetBtn = findByTestId(tree, "factory-reset-btn");
    assert.ok(resetBtn, "Factory reset button must render on System tab");

    // Clicking reboot triggers handler
    rebootBtn.props.onClick();
    resetBtn.props.onClick();
  });

  it("renders Deactivate Service buttons on Services tab", () => {
    const mockClient = createMockApiClient();
    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mockClient,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "services",
    });

    const deactVideo = findByTestId(tree, "deactivate-btn-video");
    assert.ok(deactVideo, "Deactivate button for video service must render");

    const deactAudio = findByTestId(tree, "deactivate-btn-audio");
    assert.ok(deactAudio, "Deactivate button for audio service must render");

    const deactDms = findByTestId(tree, "deactivate-btn-dms");
    assert.ok(deactDms, "Deactivate button for dms service must render");

    const deactAi = findByTestId(tree, "deactivate-btn-ai");
    assert.ok(deactAi, "Deactivate button for ai service must render");

    // Clicking deactivation triggers modal open
    deactVideo.props.onClick();
  });

  it("renders Administrator Authentication lock screen when unauthenticated", () => {
    const mockClient = createMockApiClient({
      getSession: async () => {
        throw new ProblemDetailsError({
          type: "https://sovereign.local/errors/unauthorized",
          title: "Unauthorized",
          status: 401,
          detail: "No active administrator session",
          instance: "/api/v1/auth/session",
        });
      },
    });

    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mockClient,
      initialLanguage: "en",
      initialTab: "services",
      initialAuthenticated: false,
    });

    const lockBanner = findByTestId(tree, "settings-auth-lock");
    assert.ok(lockBanner, "Lock screen banner must be rendered when unauthenticated");

    const unlockBtn = findByTestId(tree, "unlock-settings-btn");
    assert.ok(unlockBtn, "Unlock button must be displayed on lock screen");
  });

  it("withholds protected settings content while session check is pending (E11-REQ-01e)", () => {
    const mockClient = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage
        apiClientOverride={mockClient}
        initialLanguage="en"
        initialTab="ai"
        initialAISettings={defaultSettings}
      />
    );
    assert.ok(html.includes('data-testid="settings-auth-checking"'), "renders checking placeholder before auth resolves");
    assert.ok(!html.includes('data-testid="ai-settings-panel"'), "must withhold protected AI settings panel");
  });

  it("reloads settings, health, services, AI, and storage state on login success (E11-REQ-01f)", async () => {
    const called: string[] = [];
    const mockClient = createMockApiClient({
      getSettings: async () => { called.push("settings"); return { update_channel: "stable", hostname: "sovereign.local" } as any; },
      getHealth: async () => { called.push("health"); return { status: "ok", version: "v1.2.3", database: "connected" } as any; },
      getIngressStatus: async () => { called.push("ingress"); return { status: "ok", caddy_connected: true, mdns_active: true, hostname: "sovereign.local", routes: [] } as any; },
      getBootStatus: async () => { called.push("boot"); return { mode: "operational", diagnostics_completed: true, clean_shutdown: true, message: "ok" } as any; },
      getRevisions: async () => { called.push("revisions"); return { revisions: [], total: 0 } as any; },
      getServices: async () => { called.push("services"); return { services: [] } as any; },
      getAISettings: async () => { called.push("ai-settings"); return defaultSettings; },
      getAIModels: async () => { called.push("ai-models"); return defaultModels; },
      getAIModelDownloads: async () => { called.push("ai-downloads"); return { downloads: [] }; },
      getDisks: async () => { called.push("disks"); return { disks: [] }; },
      getStorageStatus: async () => { called.push("storage-status"); return { status: "ok", pool_type: "local", mount_point: "/data", total_bytes: 100, used_bytes: 10, available_bytes: 90 } as any; },
    });

    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mockClient,
      initialAuthenticated: false,
      initialLanguage: "en",
      initialTab: "ai",
    });

    function findByType(node: any, type: any): any {
      if (!node) return null;
      if (node.type === type) return node;
      if (node.props?.children) {
        const children = Array.isArray(node.props.children) ? node.props.children : [node.props.children];
        for (const child of children) {
          const found = findByType(child, type);
          if (found) return found;
        }
      }
      return null;
    }

    const loginModal = findByType(tree, AdminLoginModal);
    assert.ok(loginModal, "AdminLoginModal must exist");
    loginModal.props.onSuccess();
    await new Promise((r) => setTimeout(r, 20));

    for (const key of ["settings", "health", "services", "ai-settings", "ai-models", "disks", "storage-status"]) {
      assert.ok(called.includes(key), `expected ${key} to reload after login`);
    }
  });

  it("ignores non-value navigation keys on AI sliders (E11-REQ-01b)", () => {
    assert.equal(isSliderValueKey("Tab"), false);
    assert.equal(isSliderValueKey("Shift"), false);
    assert.equal(isSliderValueKey("Escape"), false);
    assert.equal(isSliderValueKey("ArrowRight"), true);
    assert.equal(isSliderValueKey("ArrowLeft"), true);

    let gpuCalls = 0;
    let idleCalls = 0;
    const tree = renderComponent(AISettingsTab, {
      t: translations.en,
      aiSettings: { ...defaultSettings, has_gpu: true },
      activeModelObj: defaultModels.models[0],
      isCpuOnly: false,
      reloadNotice: null,
      setReloadNotice: () => {},
      actionError: null,
      setActionError: () => {},
      generationPreset: "balanced",
      onPresetChange: () => {},
      onContextLengthChange: () => {},
      sliderGpuLayers: null,
      setSliderGpuLayers: () => {},
      onGpuLayersChange: () => { gpuCalls += 1; },
      sliderIdleTimeout: null,
      setSliderIdleTimeout: () => {},
      onIdleTimeoutChange: () => { idleCalls += 1; },
      isReloading: false,
      onReloadEngine: () => {},
      onOpenLogs: () => {},
      models: defaultModels.models,
      activatingModel: null,
      onSwitchModel: () => {},
      setModelToDelete: () => {},
      downloadError: null,
      setDownloadError: () => {},
      downloadUrl: "",
      setDownloadUrl: () => {},
      downloadSha256: "",
      setDownloadSha256: () => {},
      downloadFilename: "",
      setDownloadFilename: () => {},
      isStartingDownload: false,
      onStartDownload: () => {},
      downloads: [],
      onCancelDownload: () => {},
    });

    function findById(node: any, id: string): any {
      if (!node) return null;
      if (node.props?.id === id) return node;
      if (node.props?.children) {
        const children = Array.isArray(node.props.children) ? node.props.children : [node.props.children];
        for (const child of children) {
          const found = findById(child, id);
          if (found) return found;
        }
      }
      return null;
    }

    const gpuSlider = findById(tree, "gpu-layers-slider");
    const idleSlider = findById(tree, "idle-timeout-slider");
    assert.ok(gpuSlider && idleSlider);

    for (const key of ["Tab", "Shift", "Escape", "Control"]) {
      gpuSlider.props.onKeyUp({ key, target: { value: "33" } });
      idleSlider.props.onKeyUp({ key, target: { value: "300" } });
    }
    assert.equal(gpuCalls, 0, "Tab/Shift/Escape must not trigger GPU layers update");
    assert.equal(idleCalls, 0, "Tab/Shift/Escape must not trigger idle timeout update");

    gpuSlider.props.onKeyUp({ key: "ArrowRight", target: { value: "34" } });
    idleSlider.props.onKeyUp({ key: "ArrowUp", target: { value: "360" } });
    assert.equal(gpuCalls, 1, "ArrowRight triggers GPU layers update");
    assert.equal(idleCalls, 1, "ArrowUp triggers idle timeout update");
  });

  it("resolves settings tab from ?tab= query param with hash fallback (E11-REQ-01d)", () => {
    assert.equal(resolveSettingsTab("services", ""), "services");
    assert.equal(resolveSettingsTab("storage", "#ai"), "storage");
    assert.equal(resolveSettingsTab("ai-backend", null), "ai");
    assert.equal(resolveSettingsTab(null, "#system"), "system");
    assert.equal(resolveSettingsTab("invalid", "#gpu"), "gpu");
    assert.equal(resolveSettingsTab("invalid", "#invalid"), null);
  });

  it("uses canonical 'llama' backend ID for AI rollback (E11-REQ-01a)", async () => {
    let rolledBackId = "";
    const mock = createMockApiClient({
      rollbackService: async (id: string) => {
        rolledBackId = id;
        return { status: "running", health: "healthy" } as any;
      },
      getRevisions: async () => ({
        revisions: [
          {
            id: 2,
            service_id: "llama",
            old_image: "ghcr.io/ggml-org/llama.cpp:server-b4000",
            new_image: "ghcr.io/ggml-org/llama.cpp:server-b4100",
            created_at: "2026-10-18T03:00:00Z",
          },
        ],
      }) as any,
    });

    assert.equal(BACKEND_SERVICE_MAP.ai, "llama");
    assert.equal(LIFECYCLE_SERVICE_MAP.ai, "ai");
    assert.equal(LIFECYCLE_SERVICE_MAP.audio, "audio");

    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mock,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "services",
      initialRollbackServiceTarget: { id: "ai", name: "Local AI", icon: "⚡" },
      initialRevisionsMap: {
        ai: {
          currentVersion: "server-b4100",
          previousVersion: "server-b4000",
          snapshotTimestamp: "2026-10-18T03:00:00Z",
        },
      },
    });

    const confirmBtn = findByTestId(tree, "confirm-rollback-ai");
    assert.ok(confirmBtn, "Confirm rollback button for AI must exist");
    await confirmBtn.props.onClick();
    assert.equal(rolledBackId, "llama", "AI rollback must call backend with canonical 'llama' ID");
  });

  it("parses dynamic byte counts from HTTP 507 detail with safe fallback (E11-REQ-01n)", () => {
    const t = translations.en;
    const avail = 3 * 1024 * 1024 * 1024;
    const req = 8 * 1024 * 1024 * 1024;
    const buf = 5 * 1024 * 1024 * 1024;
    const detail = `insufficient storage space: available ${avail} bytes, required ${req} bytes (including ${buf} bytes safety buffer)`;
    const msg = formatStorage507Warning(detail, t);
    assert.ok(msg.includes("8 GB"), `expected 8 GB required in ${msg}`);
    assert.ok(msg.includes("3 GB"), `expected 3 GB available in ${msg}`);
    assert.ok(!msg.includes("4.7 GB") && !msg.includes("9.7 GB"), "must not use hardcoded sizes");

    const fallback = formatStorage507Warning("disk full", t);
    assert.equal(fallback, t.storageWarningFallback);
  });

  it("persists and reloads generation preset via updateAISettings (E11-REQ-01o / 01o2)", async () => {
    let submitted: any = null;
    const mock = createMockApiClient({
      updateAISettings: async (req: any) => {
        submitted = req;
        return { ...defaultSettings, ...req };
      },
    });

    const tree = renderComponent(SettingsPage, {
      apiClientOverride: mock,
      initialAuthenticated: true,
      initialLanguage: "en",
      initialTab: "ai",
      initialAISettings: { ...defaultSettings, preset: "creative" } as any,
    });

    function findRadios(node: any, out: any[] = []): any[] {
      if (!node) return out;
      if (node.props?.role === "radio") out.push(node);
      if (typeof node.type === "function") {
        try {
          findRadios(renderComponent(node.type, node.props), out);
        } catch {
          // ignore
        }
      }
      if (node.props?.children) {
        const children = Array.isArray(node.props.children) ? node.props.children : [node.props.children];
        for (const child of children) findRadios(child, out);
      }
      return out;
    }

    const radios = findRadios(tree);
    const creativeRadio = radios.find((r) => r.props?.children === translations.en.presetCreative);
    const preciseRadio = radios.find((r) => r.props?.children === translations.en.presetPrecise);
    assert.ok(creativeRadio && preciseRadio);
    assert.equal(creativeRadio.props["aria-checked"], true, "reloaded preset 'creative' must be active");

    await preciseRadio.props.onClick();
    assert.deepEqual(submitted, { preset: "precise" });
  });

  it("offers SMB and NFS options and forwards selected protocol in StorageSettingsTab (E11-REQ-01p / 01p2)", () => {
    let selectedProtocol: "smb" | "nfs" = "smb";
    const html = renderToStaticMarkup(
      <StorageSettingsTab
        t={translations.en}
        disks={[]}
        storageStatus={null}
        nasProtocol="nfs"
        setNasProtocol={(v) => { selectedProtocol = v; }}
        nasHost="192.168.1.50"
        setNasHost={() => {}}
        nasShare="/exports/media"
        setNasShare={() => {}}
        nasUsername=""
        setNasUsername={() => {}}
        nasPassword=""
        setNasPassword={() => {}}
        nasTestStatus="idle"
        nasTestMessage={null}
        nasMountStatus="idle"
        nasMountMessage={null}
        onTestNAS={() => {}}
        onMountNAS={() => {}}
      />
    );
    assert.ok(html.includes('data-testid="nas-protocol-select"'));
    assert.ok(html.includes('value="smb"'));
    assert.ok(html.includes('value="nfs"'));

    const tree = renderComponent(StorageSettingsTab, {
      t: translations.en,
      disks: [],
      storageStatus: null,
      nasProtocol: "smb",
      setNasProtocol: (v: "smb" | "nfs") => { selectedProtocol = v; },
      nasHost: "192.168.1.50",
      setNasHost: () => {},
      nasShare: "/exports/media",
      setNasShare: () => {},
      nasUsername: "",
      setNasUsername: () => {},
      nasPassword: "",
      setNasPassword: () => {},
      nasTestStatus: "idle" as const,
      nasTestMessage: null,
      nasMountStatus: "idle" as const,
      nasMountMessage: null,
      onTestNAS: () => {},
      onMountNAS: () => {},
    });
    const select = findByTestId(tree, "nas-protocol-select");
    select.props.onChange({ target: { value: "nfs" } });
    assert.equal(selectedProtocol, "nfs");
  });

  it("renders live service statuses in ServicesSettingsTab instead of hardcoded healthy badges (E11-REQ-01q)", () => {
    const liveServices: any[] = [
      { id: "jellyfin", name: "Jellyfin", status: "running", health: "degraded", icon: "🎬", category: "video", endpoints: [], compose_file: "" },
      { id: "navidrome", name: "Navidrome", status: "stopped", health: "stopped", icon: "🎵", category: "audio", endpoints: [], compose_file: "" },
      { id: "paperless", name: "Paperless", status: "starting", health: "starting", icon: "📑", category: "dms", endpoints: [], compose_file: "" },
      { id: "llama", name: "Llama", status: "error", health: "unhealthy", icon: "⚡", category: "ai", endpoints: [], compose_file: "" },
    ];
    assert.equal(resolveServiceRowStatus("video", liveServices), "degraded");
    assert.equal(resolveServiceRowStatus("audio", liveServices), "stopped");
    assert.equal(resolveServiceRowStatus("dms", liveServices), "starting");
    assert.equal(resolveServiceRowStatus("ai", liveServices), "error");

    const html = renderToStaticMarkup(
      <ServicesSettingsTab
        t={translations.en}
        services={liveServices}
        onSelectRollbackTarget={() => {}}
        onOpenDestructiveModal={() => {}}
      />
    );
    assert.ok(html.includes('data-status="degraded"'));
    assert.ok(html.includes('data-status="stopped"'));
    assert.ok(html.includes('data-status="starting"'));
    assert.ok(html.includes('data-status="error"'));
    assert.ok(!html.includes(translations.en.runningHealthy), "must not show hardcoded Running Healthy badges");
  });

  it("renders Install & Start, Start, Restart, and Auto-start switch in ServicesSettingsTab", () => {
    const liveServices: any[] = [
      { id: "jellyfin", name: "Jellyfin", status: "running", health: "healthy", image_downloaded: true, auto_start: true },
      { id: "navidrome", name: "Navidrome", status: "inactive", health: "unknown", image_downloaded: false, auto_start: false },
      { id: "audiobookshelf", name: "Audiobookshelf", status: "inactive", health: "unknown", image_downloaded: false, auto_start: false },
      { id: "paperless", name: "Paperless", status: "inactive", health: "unknown", image_downloaded: true, auto_start: false },
    ];
    const html = renderToStaticMarkup(
      <ServicesSettingsTab
        t={translations.en}
        services={liveServices}
        onActivateService={() => {}}
        onRestartService={() => {}}
        onToggleAutoStart={() => {}}
        onSelectRollbackTarget={() => {}}
        onOpenDestructiveModal={() => {}}
      />
    );
    assert.ok(html.includes('data-testid="autostart-toggle-video"'));
    assert.ok(html.includes('aria-checked="true"'));
    assert.ok(html.includes('data-testid="restart-btn-video"'));
    assert.ok(html.includes('data-testid="activate-btn-audio"'));
    assert.ok(html.includes("Install &amp; Start"));
    assert.ok(html.includes(translations.en.notInstalled));
    assert.ok(html.includes('data-testid="activate-btn-dms"'));
    assert.ok(html.includes(translations.en.startService));
  });

  it("defaults SettingsPage to the first sidebar tab (Services)", () => {
    const mock = createMockApiClient();
    const html = renderToStaticMarkup(
      <SettingsPage apiClientOverride={mock} initialAuthenticated={true} initialLanguage="en" />
    );
    assert.ok(html.includes(translations.en.servicesTabDesc), "default settings view must be Services tab");
    assert.ok(html.includes('data-testid="service-row-audio"'), "renders service rows by default");
  });

  it("shows partially installed state and member chips for audio bundle when Navidrome runs without Audiobookshelf", () => {
    const liveServices: any[] = [
      { id: "navidrome", name: "Navidrome", status: "running", health: "healthy", image_downloaded: true, auto_start: true },
      { id: "audiobookshelf", name: "Audiobookshelf", status: "inactive", health: "unknown", image_downloaded: false, auto_start: false },
    ];
    const html = renderToStaticMarkup(
      <ServicesSettingsTab
        t={translations.en}
        services={liveServices}
        onActivateService={() => {}}
        onRestartService={() => {}}
        onToggleAutoStart={() => {}}
        onSelectRollbackTarget={() => {}}
        onOpenDestructiveModal={() => {}}
      />
    );
    assert.ok(html.includes('data-testid="service-install-badge-audio"'));
    assert.ok(html.includes('data-install-state="partial"'), "audio bundle must be marked partial, not missing");
    assert.ok(html.includes(translations.en.partiallyInstalled), "shows Partially installed badge");
    assert.ok(html.includes('data-testid="service-member-navidrome"'));
    assert.ok(html.includes('data-member-state="healthy"'));
    assert.ok(html.includes('data-testid="service-member-audiobookshelf"'));
    assert.ok(html.includes('data-member-state="missing"'));
    assert.ok(html.includes("Install Audiobookshelf"), "activate button names the missing companion");
  });

  it("forwards localized factory-reset and preview tokens and redirects to /setup on reset (E11-REQ-01h / 01i / 02a)", async () => {
    let sentFactoryToken = "";
    let sentPreviewPayload: Record<string, string> | null = null;
    let navigatedTo = "";
    const mock = createMockApiClient({
      factoryReset: async (token: string) => {
        sentFactoryToken = token;
        return { status: "resetting", message: "ok" };
      },
      updateSettings: async (settings: Record<string, string>) => {
        sentPreviewPayload = settings;
        return { status: "ok" };
      },
    });

    const routerOverride = { replace: (url: string) => { navigatedTo = url; } };
    const resetResult = await executeDestructiveAction({
      actionType: "factory-reset",
      confirmationToken: "LÖSCHEN",
      client: mock,
      routerOverride,
    });
    assert.equal(sentFactoryToken, "LÖSCHEN", "must forward exact localized token");
    assert.equal(navigatedTo, "/setup", "must navigate to /setup after factory reset");
    assert.equal(resetResult.redirectedTo, "/setup");

    const previewResult = await executeDestructiveAction({
      actionType: "preview-channel",
      confirmationToken: "VORSCHAU",
      client: mock,
      routerOverride,
    });
    assert.deepEqual(sentPreviewPayload, { update_channel: "preview", confirmation: "VORSCHAU" });
    assert.equal(previewResult.nextChannel, "preview");

    // Verify localized preview toast copy exists in all 4 locales
    for (const lang of ["en", "de", "es", "fr"] as Language[]) {
      assert.ok(translations[lang].previewChannelToastSuccess.length > 0, `${lang} preview toast copy`);
    }
  });

  it("formats model modified_at deterministically in UTC ISO date (E11-REQ-01k)", () => {
    assert.equal(formatIsoDate("2026-10-15T23:59:59Z"), "2026-10-15");
    assert.equal(formatIsoDate("invalid-date"), "—");
    assert.equal(formatIsoDate(null), "—");
  });
});
