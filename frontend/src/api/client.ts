export class APIError extends Error {
  status: number;
  code?: string;
  data?: Record<string, unknown>;
  constructor(status: number, message: string, code?: string, data?: Record<string, unknown>) {
    super(message);
    this.status = status;
    this.code = code;
    this.data = data;
  }
}

export async function bootstrapHashAuth(): Promise<boolean> {
  if (typeof window === "undefined") return false;
  const hash = window.location.hash || "";
  const m = hash.match(/token=([^&]+)/);
  if (!m) return false;
  const token = decodeURIComponent(m[1]);
  try {
    const res = await fetch("/api/v1/auth", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token }),
    });
    return res.ok;
  } catch {
    return false;
  } finally {
    // Strip secret from address bar even on network errors.
    window.history.replaceState(null, "", window.location.pathname + window.location.search);
  }
}

export async function api<T = unknown>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const headers: Record<string, string> = {
    ...(options.headers as Record<string, string> | undefined),
  };
  if (options.body && !headers["Content-Type"]) {
    headers["Content-Type"] = "application/json";
  }
  const res = await fetch(path, {
    credentials: "same-origin",
    ...options,
    headers,
  });
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    let code: string | undefined;
    let payload: Record<string, unknown> | undefined;
    try {
      const data = (await res.json()) as Record<string, unknown>;
      if (data && typeof data === "object") {
        payload = data;
        if (typeof data.error === "string" && data.error) msg = data.error;
        if (typeof data.code === "string" && data.code) code = data.code;
      }
    } catch {
      // ignore non-JSON error bodies
    }
    throw new APIError(res.status, msg, code, payload);
  }
  const text = await res.text();
  if (!text) return {} as T;
  return JSON.parse(text) as T;
}

export interface ProfileEntry {
  id: string;
  name: string;
  kind: "local" | "synced";
  academic_mode?: "school" | "university";
  provider?: string;
  db_path: string;
}

export interface AppInfo {
  version: string;
  schema_version: number;
  desktop_mode: boolean;
  onboarding_needed: boolean;
  owner: string;
  language: "ru" | "en";
  theme: string;
  ui_mode: "simple" | "advanced";
  academic_mode?: "school" | "university";
  enabled_modules?: Record<string, boolean>;
  check_updates?: boolean;
  offline_mode?: boolean;
  privacy_mode?: boolean;
  has_pin?: boolean;
  has_recovery?: boolean;
  secrets_encrypted?: boolean;
  active_profile_id?: string;
  profiles?: ProfileEntry[];
  desktop: {
    launch_at_login: boolean;
    minimize_to_tray: boolean;
    notifications: boolean;
    lan_access: boolean;
    lan_url?: string;
    lan_qr?: string;
    quick_capture_hotkey?: string;
    quiet_hours_enabled?: boolean;
    quiet_hours_start?: string;
    quiet_hours_end?: string;
    evening_digest_enabled?: boolean;
    evening_digest_time?: string;
  };
  providers_count: number;
}

export interface ActivityItem {
  id: number;
  title: string;
  category: string;
  day: number;
  start_time: string;
  end_time?: string;
  location?: string;
  color?: string;
  notes?: string;
  enabled: boolean;
}

export interface ProviderDescriptor {
  id: string;
  status: "active" | "coming_soon";
  portal_url: string;
  login_url?: string;
  supports_esia?: boolean;
  supports_csv?: boolean;
  beta?: boolean;
  name: Record<string, string>;
  short_name: Record<string, string>;
  regions: Record<string, string>;
  description: Record<string, string>;
  coming_soon_msg?: Record<string, string>;
}

export interface ProviderAccount {
  id: number;
  provider: string;
  external_account_id: string;
  display_name: string;
  school?: string;
  class_name?: string;
  enabled: boolean;
  poll_interval_min: number;
  pause_night: boolean;
  pause_holidays: boolean;
  status: string;
  last_sync_at?: string;
  last_error?: string;
  token_expires_at?: string;
  token_expiring_soon?: boolean;
  session_expired?: boolean;
}

export interface ExternalProfile {
  external_id: string;
  full_name: string;
  school?: string;
  class_name?: string;
  academic_year?: string;
}
