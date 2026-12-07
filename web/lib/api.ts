export const API_BASE = (
  process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080"
).replace(/\/$/, "");

export function getWsBase(): string {
  if (API_BASE.startsWith("https://")) {
    return API_BASE.replace(/^https:\/\//, "wss://");
  }
  return API_BASE.replace(/^http:\/\//, "ws://");
}

export function getSessionToken(): string | null {
  if (typeof document === "undefined") return null;
  const value = `; ${document.cookie}`;
  const parts = value.split("; telegent_session=");
  if (parts.length === 2) {
    return parts.pop()?.split(";").shift() || null;
  }
  return null;
}

export function setSessionToken(token: string): void {
  if (typeof document === "undefined") return;
  const secure = window.location.protocol === "https:" ? "; Secure" : "";
  document.cookie = `telegent_session=${encodeURIComponent(token)}; path=/; max-age=86400; SameSite=Lax${secure}`;
}

export function clearSessionToken(): void {
  if (typeof document === "undefined") return;
  document.cookie = "telegent_session=; path=/; max-age=0; SameSite=Lax";
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export async function apiFetch<T>(
  path: string,
  options: RequestInit & { auth?: boolean } = {}
): Promise<T> {
  const { auth = true, headers, ...rest } = options;
  const reqHeaders = new Headers(headers);

  if (rest.body && !reqHeaders.has("Content-Type")) {
    reqHeaders.set("Content-Type", "application/json");
  }
  if (auth) {
    const token = getSessionToken();
    if (token) {
      reqHeaders.set("Authorization", `Bearer ${token}`);
    }
  }

  const res = await fetch(`${API_BASE}${path}`, {
    ...rest,
    headers: reqHeaders,
  });

  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }

  if (!res.ok) {
    const errObj = parsed as { error?: { code?: string; message?: string } } | null;
    const code = errObj?.error?.code || "request_failed";
    const msg =
      errObj?.error?.message ||
      (typeof parsed === "string" && parsed) ||
      `Request failed (${res.status})`;
    throw new ApiError(res.status, code, msg);
  }

  return parsed as T;
}
