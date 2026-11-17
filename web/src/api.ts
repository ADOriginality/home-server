/** Error returned by the DriveFlix API: { error: { code, message, until? } }. */
export class ApiError extends Error {
  status: number;
  code: string;
  until?: string;
  constructor(status: number, code: string, message: string, until?: string) {
    super(message);
    this.status = status;
    this.code = code;
    this.until = until;
  }
}

type Listener = () => void;
const signedOutListeners = new Set<Listener>();

/** Called whenever the server says the session is gone (401). */
export function onSignedOut(fn: Listener): () => void {
  signedOutListeners.add(fn);
  return () => signedOutListeners.delete(fn);
}

export async function request<T>(method: string, url: string, body?: unknown): Promise<T> {
  const res = await fetch(url, {
    method,
    credentials: "same-origin",
    headers: {
      "X-Requested-With": "DriveFlix",
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return undefined as T;
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    /* empty or non JSON body */
  }
  if (!res.ok) {
    const e = (data as { error?: { code?: string; message?: string; until?: string } } | null)?.error;
    const err = new ApiError(res.status, e?.code ?? "error", e?.message ?? `Server returned ${res.status}`, e?.until);
    if (res.status === 401 && !url.includes("/auth/")) signedOutListeners.forEach((fn) => fn());
    // This device has not picked who is watching: show "Who's watching?".
    if (res.status === 409 && e?.code === "choose_profile") signedOutListeners.forEach((fn) => fn());
    throw err;
  }
  return data as T;
}

export const get = <T>(url: string) => request<T>("GET", url);
export const post = <T>(url: string, body?: unknown) => request<T>("POST", url, body);
export const patch = <T>(url: string, body?: unknown) => request<T>("PATCH", url, body);
export const del = <T>(url: string) => request<T>("DELETE", url);

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
