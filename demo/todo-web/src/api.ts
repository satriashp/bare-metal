// Client for the todo-core REST API.
//
// Requests go to /api/* on the same origin. nginx (production) or the Vite
// dev server (development) strips the /api prefix and forwards to todo-core,
// so the browser never makes a cross-origin call and todo-core needs no CORS.

export interface Todo {
  id: number;
  text: string;
  done: boolean;
}

export interface TodoPatch {
  text?: string;
  done?: boolean;
}

// Mirrors todo-core's validation so the UI can stop bad input early.
export const MAX_TEXT_LENGTH = 500;

const BASE = "/api";

/** An error response from the API, carrying todo-core's message. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(BASE + path, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "Cannot reach the server. Check your connection and try again.");
  }

  if (res.status === 204) {
    return undefined as T;
  }

  // todo-core always answers {"error": "..."} on failure; a proxy in front
  // of it (502/504 from nginx) may answer with HTML, so fall back gracefully.
  const data: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, errorMessage(res.status, data));
  }
  return data as T;
}

export function errorMessage(status: number, data: unknown): string {
  if (data && typeof data === "object" && "error" in data && typeof data.error === "string") {
    return data.error;
  }
  if (status === 502 || status === 503 || status === 504) {
    return "The todo service is unavailable right now. Try again in a moment.";
  }
  return `Request failed (HTTP ${status})`;
}

export const api = {
  list: () => request<Todo[]>("GET", "/todos"),
  create: (text: string) => request<Todo>("POST", "/todos", { text }),
  update: (id: number, patch: TodoPatch) => request<Todo>("PATCH", `/todos/${id}`, patch),
  remove: (id: number) => request<void>("DELETE", `/todos/${id}`),
};
