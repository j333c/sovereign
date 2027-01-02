import type { StatusLevel } from "@/components/StatusBadge";

export const SERVICE_ID_MAP: Record<string, string> = {
  jellyfin: "video",
  video: "video",
  navidrome: "audio",
  audiobookshelf: "audio",
  audio: "audio",
  paperless: "dms",
  dms: "dms",
  "open-webui": "ai",
  openwebui: "ai",
  chat: "ai",
  "llama-server": "ai",
  llama: "ai",
  ai: "ai",
  ripper: "optical",
  optical: "optical",
  dvd: "optical",
  "disc-ripper": "optical",
};

export const BACKEND_SERVICE_MAP: Record<string, string> = {
  video: "jellyfin",
  audio: "navidrome",
  dms: "paperless",
  ai: "llama",
  optical: "ripper",
};

// LIFECYCLE_SERVICE_MAP preserves bundle IDs ("ai", "audio") for activate, restart,
// deactivate, and auto-start operations so all companion spokes (e.g. Open WebUI and
// Audiobookshelf) are managed together, while BACKEND_SERVICE_MAP remains mapped to
// the primary canonical spoke for rollback/revisions.
export const LIFECYCLE_SERVICE_MAP: Record<string, string> = {
  video: "jellyfin",
  audio: "audio",
  dms: "paperless",
  ai: "ai",
  optical: "ripper",
};

export function mapServiceStatus(status?: string, health?: string): StatusLevel {
  const s = (status || "").toLowerCase().trim();
  const h = (health || "").toLowerCase().trim();

  if (s === "starting" || h === "starting") {
    return "starting";
  }
  if (
    s === "inactive" ||
    s === "stopped" ||
    h === "inactive" ||
    h === "stopped"
  ) {
    return "stopped";
  }
  if (s === "error" || h === "unhealthy" || h === "error") {
    return "error";
  }
  if (
    s === "degraded" ||
    s === "safe_recovery" ||
    h === "degraded" ||
    s === "amber" ||
    h === "amber"
  ) {
    return "degraded";
  }
  if (
    s === "healthy" ||
    s === "operational" ||
    s === "running" ||
    h === "healthy" ||
    h === "operational" ||
    h === "running"
  ) {
    return "healthy";
  }
  return "healthy";
}
