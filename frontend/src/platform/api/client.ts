/**
 * Typed API Client for EasyMourningReport.
 * Handles same-origin requests, session cookies, CSRF guards, and structured errors.
 * Every failure reaches the caller as an ApiError with Ukrainian text: the server's own message when it sent one,
 * else a message chosen by status; a network failure is status 0. Only an abort is rethrown as it is.
 */

import { ukPlatform } from "../i18n";

export class ApiError extends Error {
  status: number;
  data: unknown;

  constructor(message: string, status: number, data?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.data = data;
  }
}

/** Status 0: the request never reached the server (offline, DNS, connection reset). */
export const NETWORK_ERROR_STATUS = 0;

/** The message for an error response that carries none of its own (an HTML page from the tunnel, an empty body). */
export function statusMessage(status: number): string {
  if (status === 502 || status === 503 || status === 504 || (status >= 520 && status <= 530)) return ukPlatform.common.serverUnavailable;
  return ukPlatform.common.serverError(status);
}

function isAbort(err: unknown): boolean {
  return typeof err === "object" && err !== null && (err as { name?: string }).name === "AbortError";
}

interface RequestOptions extends Omit<RequestInit, "body"> {
  params?: Record<string, string | number | boolean | undefined | null>;
  body?: unknown;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { params, body, headers: customHeaders, ...rest } = options;

  let url = path;
  if (params) {
    const searchParams = new URLSearchParams();
    for (const [key, val] of Object.entries(params)) {
      if (val !== undefined && val !== null) {
        searchParams.set(key, String(val));
      }
    }
    const queryString = searchParams.toString();
    if (queryString) {
      url += (url.includes("?") ? "&" : "?") + queryString;
    }
  }

  const headers: Record<string, string> = {
    "X-Requested-With": "fetch",
    Accept: "application/json",
  };

  if (!(body instanceof FormData)) {
    headers["Content-Type"] = "application/json";
  }

  if (customHeaders) {
    Object.assign(headers, customHeaders);
  }

  let response: Response;
  try {
    response = await fetch(url, {
      ...rest,
      headers,
      credentials: "same-origin",
      body: body instanceof FormData ? body : body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch (err) {
    // Cancellation (React Query, the passkey flow's signal) must stay an AbortError.
    if (isAbort(err)) throw err;
    throw new ApiError(ukPlatform.auth.networkError, NETWORK_ERROR_STATUS, err);
  }

  if (!response.ok) {
    let errorMessage = statusMessage(response.status);
    let errorData: unknown = null;

    try {
      const json = await response.json();
      errorData = json;
      if (typeof json === "object" && json !== null) {
        if ("detail" in json && typeof json.detail === "string") {
          errorMessage = json.detail;
        } else if ("message" in json && typeof json.message === "string") {
          errorMessage = json.message;
        } else if ("errors" in json && Array.isArray(json.errors)) {
          errorMessage = json.errors.map((e: { msg?: string }) => e.msg || "").filter(Boolean).join("; ") || errorMessage;
        }
      }
    } catch {
      // Not JSON response
    }

    throw new ApiError(errorMessage, response.status, errorData);
  }

  if (response.status === 204) {
    return null as T;
  }

  try {
    return (await response.json()) as T;
  } catch (err) {
    // An HTML page with status 200 (a captive portal, a proxy) is not our answer.
    if (isAbort(err)) throw err;
    throw new ApiError(statusMessage(response.status), response.status, err);
  }
}

export const api = {
  get: <T>(url: string, options?: RequestOptions) => request<T>(url, { ...options, method: "GET" }),
  post: <T>(url: string, body?: unknown, options?: RequestOptions) =>
    request<T>(url, { ...options, method: "POST", body }),
  put: <T>(url: string, body?: unknown, options?: RequestOptions) =>
    request<T>(url, { ...options, method: "PUT", body }),
  patch: <T>(url: string, body?: unknown, options?: RequestOptions) =>
    request<T>(url, { ...options, method: "PATCH", body }),
  delete: <T>(url: string, options?: RequestOptions) =>
    request<T>(url, { ...options, method: "DELETE" }),
  upload: <T>(url: string, formData: FormData, options?: RequestOptions) =>
    request<T>(url, { ...options, method: "POST", body: formData }),
};
