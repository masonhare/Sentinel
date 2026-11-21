import { notifyLiveUpdate } from "../liveUpdates";
import { portalSession } from "../portalSession";
import type {
  ApiBaseline,
  ApiActivitySummary,
  ApiExplanation,
  ApiChange,
  ApiDevice,
  ApiError,
  ApiObservation,
  HealthResponse,
  ApiOverview,
  RuntimeConfig,
  ApiTestAlertResult,
  ApiDiagnostics,
} from "./types";

export const AUTH_TOKEN_STORAGE_KEY = "sentinel_auth_token";

export function getAuthToken(): string {
  try {
    return localStorage.getItem(AUTH_TOKEN_STORAGE_KEY) || "";
  } catch {
    return "";
  }
}

export function setAuthToken(token: string): void {
  try {
    if (token.trim()) {
      localStorage.setItem(AUTH_TOKEN_STORAGE_KEY, token.trim());
    } else {
      localStorage.removeItem(AUTH_TOKEN_STORAGE_KEY);
    }
  } catch {
    // localStorage may be restricted in sandboxed environments
  }
}

export function applyAuth(init?: RequestInit): RequestInit {
  const portal = portalSession();
  if (portal) {
    const headers = new Headers(init?.headers);
    headers.set("X-Sentinel-Workspace", portal.workspace);
    headers.set("X-Sentinel-CSRF", portal.csrf);
    return { ...init, headers, credentials: "same-origin" };
  }
  const token = getAuthToken();
  if (!token) return init || {};
  const headers = new Headers(init?.headers);
  if (!headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  return {
    ...init,
    headers,
  };
}

async function getJson<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, applyAuth(init));

  if (!response.ok) {
    let message = `Request failed with status ${response.status}`;
    try {
      const body = (await response.json()) as Partial<ApiError>;
      if (body.error) {
        message = body.error;
      }
    } catch {
      // response not json; keep the default message
    }
    throw new Error(message);
  }

  const value = (await response.json()) as T;
  if (init?.method && init.method !== "GET") notifyLiveUpdate();
  return value;
}

export async function getHealth(signal?: AbortSignal): Promise<HealthResponse> {
  const response = await fetch("/api/health", applyAuth({ signal }));
  const body = await response.json().catch(() => {
    throw new Error(`Readiness request failed with status ${response.status}`);
  });
  // An unready service intentionally returns 503 with a readiness report.
  if (
    (response.ok || response.status === 503) &&
    typeof body.ready === "boolean"
  ) {
    return body as HealthResponse;
  }
  throw new Error(
    body.error || `Readiness request failed with status ${response.status}`,
  );
}

export function getDevices(signal?: AbortSignal) {
  return getJson<ApiDevice[]>("/api/devices", { signal });
}

export function getChanges(
  signal?: AbortSignal,
  filters?: { deviceId?: string; risk?: string; status?: string },
) {
  const query = new URLSearchParams(
    Object.entries(filters || {}).filter(([, value]) => Boolean(value)) as [
      string,
      string,
    ][],
  );
  return getJson<ApiChange[]>(`/api/changes${query.size ? `?${query}` : ""}`, {
    signal,
  });
}

export function getChange(id: string, signal?: AbortSignal) {
  return getJson<ApiChange>(`/api/changes/${encodeURIComponent(id)}`, {
    signal,
  });
}

export const getBaseline = (id: string, signal?: AbortSignal) =>
  getJson<ApiBaseline>(`/api/baselines/${encodeURIComponent(id)}`, { signal });

export function getObservations(
  id: string,
  start: string,
  end: string,
  signal?: AbortSignal,
  protocol?: string,
) {
  const query = new URLSearchParams({ deviceId: id, start, end });
  if (protocol?.trim()) query.set("protocol", protocol.trim());
  return getJson<ApiObservation[]>(`/api/observations?${query}`, { signal });
}

export const updateChange = (id: string, status: ApiChange["status"]) =>
  getJson<ApiChange>(`/api/changes/${encodeURIComponent(id)}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });

export const updateNotes = (id: string, notes: string, reviewedBy: string) =>
  getJson<ApiChange>(`/api/changes/${encodeURIComponent(id)}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(reviewedBy ? { notes, reviewedBy } : { notes }),
  });

export const getOverview = (
  signal?: AbortSignal,
  start?: string,
  end?: string,
) =>
  getJson<ApiOverview>(
    `/api/overview${start && end ? `?${new URLSearchParams({ start, end })}` : ""}`,
    { signal },
  );

export const getRuntime = (signal?: AbortSignal) =>
  getJson<RuntimeConfig>("/api/runtime", { signal });

export const getExplanation = (id: string, signal?: AbortSignal) =>
  getJson<ApiExplanation>(`/api/changes/${encodeURIComponent(id)}/explanation`, { signal });

// List views never fetch raw finding evidence or repeat detection baselines.
export const getChangeSummaries = (signal?: AbortSignal) => getJson<ApiChange[]>("/api/changes?view=summary", { signal });
export const getActivitySummary = (id: string, start: string, end: string, signal?: AbortSignal) => getJson<ApiActivitySummary>(`/api/observations/summary?${new URLSearchParams({ deviceId: id, start, end })}`, { signal });

export const sendTestAlert = async (signal?: AbortSignal): Promise<ApiTestAlertResult> => {
  const response = await fetch("/api/alerts/test", applyAuth({
    method: "POST",
    headers: { "Content-Type": "application/json" },
    signal,
  }));
  const body = (await response.json()) as ApiTestAlertResult;
  if (!response.ok) {
    throw new Error(body.message || body.error || `Test alert failed with status ${response.status}`);
  }
  notifyLiveUpdate();
  return body;
};

export const getDiagnostics = (signal?: AbortSignal) =>
  getJson<ApiDiagnostics>("/api/health/diagnostics", { signal });
