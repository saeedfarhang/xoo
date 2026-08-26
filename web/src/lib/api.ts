import { filenameFromDisposition } from "./exportName";
import { apiErrorFromResponse, networkError } from "./errors";
import { saveFile } from "./saveFile";

export { ApiError, isAuthError, userMessage } from "./errors";
export type { ErrorAction } from "./errors";

export type Note = {
  id: string;
  user_id: number;
  workspace_id?: string | null;
  title: string;
  body: string;
  created_at: string;
  updated_at: string;
};

export type RepeatRule = "none" | "daily" | "weekly" | "monthly" | "weekdays";

export type ApplyScope = "this" | "future" | "series";

export type SeriesMember = {
  id: string;
  occurrence_date: string;
};

export type ChecklistItem = {
  id: string;
  checklist_id: string;
  text: string;
  done: boolean;
  position: number;
  due_date?: string | null;
  due_time?: string | null;
  template_item_key?: string | null;
  created_at: string;
  updated_at: string;
};

export type NotifyOffset = "at_due" | "1h" | "1d" | `${number}m`;

export const NOTIFY_LEAD_STEP = 5;
export const NOTIFY_LEAD_MAX = 180;

export function leadMinutesFromOffsets(offsets: string[] | undefined): number {
  if (!offsets) return 0;
  for (const o of offsets) {
    const m = /^(\d+)m$/.exec(o);
    if (!m) continue;
    const n = Number(m[1]);
    if (n >= NOTIFY_LEAD_STEP && n <= NOTIFY_LEAD_MAX) return n;
  }
  return 0;
}

export function withLeadMinutes(
  offsets: string[],
  minutes: number,
): NotifyOffset[] {
  const named: NotifyOffset[] = offsets.filter(
    (o) => o === "at_due" || o === "1h" || o === "1d",
  );
  if (minutes >= NOTIFY_LEAD_STEP) {
    const snapped = Math.min(
      NOTIFY_LEAD_MAX,
      Math.max(
        NOTIFY_LEAD_STEP,
        Math.round(minutes / NOTIFY_LEAD_STEP) * NOTIFY_LEAD_STEP,
      ),
    );
    named.push(`${snapped}m`);
  }
  return named;
}

export type Checklist = {
  id: string;
  user_id: number;
  workspace_id?: string | null;
  title: string;
  due_date?: string | null;
  due_time?: string | null;
  series_id?: string | null;
  template_id?: string | null;
  occurrence_date?: string | null;
  repeat_rule: RepeatRule;
  repeat_weekdays?: number[];
  repeat_horizon: number;
  repeat_until?: string | null;
  notify_enabled: boolean;
  notify_offsets?: NotifyOffset[];
  notify_tz: string;
  items?: ChecklistItem[];
  skipped_dates?: string[];
  series_members?: SeriesMember[];
  created_at: string;
  updated_at: string;
};

export type ChecklistInput = {
  title?: string;
  workspace_id?: string | null;
  due_date?: string | null;
  due_time?: string | null;
  clear_due_date?: boolean;
  clear_due_time?: boolean;
  repeat_rule?: RepeatRule;
  repeat_weekdays?: number[];
  repeat_horizon?: number;
  notify_enabled?: boolean;
  notify_offsets?: NotifyOffset[];
  notify_tz?: string;
  apply_scope?: ApplyScope;
};

export type ItemInput = {
  text?: string;
  done?: boolean;
  due_date?: string | null;
  due_time?: string | null;
  clear_due_date?: boolean;
  clear_due_time?: boolean;
  apply_scope?: ApplyScope;
};

export type Workspace = {
  id: string;
  user_id: number;
  parent_id?: string | null;
  title: string;
  created_at: string;
  updated_at: string;
};

export type GraphWorkspace = {
  id: string;
  title: string;
  parent_id?: string | null;
  child_workspace_count: number;
  note_count: number;
  checklist_count: number;
  updated_at: string;
};

export type GraphItem = {
  id: string;
  title: string;
  updated_at: string;
  series_id?: string | null;
  template_id?: string | null;
  occurrence_date?: string | null;
  due_date?: string | null;
};

export type GraphPayload = {
  current: Workspace | null;
  parent: Workspace | null;
  workspaces: GraphWorkspace[];
  notes: GraphItem[];
  checklists: GraphItem[];
};

export type Me = {
  id: number;
  first_name: string;
  username: string;
  login_username?: string | null;
  has_password: boolean;
};

export type AuthResponse = {
  token: string;
  user: Me;
};

export type TelegramWidgetPayload = {
  id: number;
  first_name: string;
  last_name?: string;
  username?: string;
  photo_url?: string;
  auth_date: number;
  hash: string;
};

/** Same-origin proxy (see next.config.ts rewrites) unless overridden. */
function trimBase(url: string): string {
  return url.replace(/\/$/, "");
}

const APP_API_URL = trimBase(process.env.NEXT_PUBLIC_API_URL || "/backend");
/** Telegram auth / probe. Falls back to the app API (single-instance local/dev). */
const TELEGRAM_API_URL = trimBase(
  process.env.NEXT_PUBLIC_TELEGRAM_API_URL || APP_API_URL,
);
const DEV_MODE = process.env.NEXT_PUBLIC_DEV_MODE === "true";
const TOKEN_KEY = "xoo_token";

type ApiKind = "app" | "telegram";

function apiBase(kind: ApiKind): string {
  return kind === "telegram" ? TELEGRAM_API_URL : APP_API_URL;
}

export function getSessionToken(): string {
  if (typeof window === "undefined") return "";
  try {
    return localStorage.getItem(TOKEN_KEY) || "";
  } catch {
    return "";
  }
}

export function setSessionToken(token: string) {
  try {
    localStorage.setItem(TOKEN_KEY, token);
  } catch {
    /* ignore */
  }
}

export function clearSessionToken() {
  try {
    localStorage.removeItem(TOKEN_KEY);
  } catch {
    /* ignore */
  }
}

function getInitData(): string {
  if (typeof window === "undefined") return "";
  const tg = (
    window as unknown as { Telegram?: { WebApp?: { initData?: string } } }
  ).Telegram?.WebApp;
  return tg?.initData || "";
}

function serverErrorCode(body: unknown): string | undefined {
  if (
    body &&
    typeof body === "object" &&
    "error" in body &&
    typeof (body as { error: unknown }).error === "string"
  ) {
    return (body as { error: string }).error;
  }
  return undefined;
}

async function parseBody(res: Response): Promise<unknown> {
  const text = await res.text();
  if (!text) return undefined;
  const trimmed = text.trim();
  if (!trimmed) return undefined;
  if (trimmed.startsWith("<") || trimmed.startsWith("<!")) {
    throw apiErrorFromResponse(res.status >= 400 ? res.status : 502);
  }
  try {
    return JSON.parse(trimmed) as unknown;
  } catch {
    throw apiErrorFromResponse(res.status >= 400 ? res.status : 502);
  }
}

function authHeaders(headers: Headers, needAuth: boolean) {
  if (!needAuth) return;
  const token = getSessionToken();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
    return;
  }
  const initData = getInitData();
  if (initData) {
    headers.set("Authorization", `tma ${initData}`);
  } else if (DEV_MODE) {
    headers.set("X-Dev-User-Id", "1");
  }
}

async function api<T>(
  path: string,
  options: RequestInit = {},
  opts?: { auth?: boolean; api?: ApiKind },
): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set("Content-Type", "application/json");
  headers.set("Accept", "application/json");
  authHeaders(headers, opts?.auth !== false);

  const base = apiBase(opts?.api ?? "app");
  let res: Response;
  try {
    res = await fetch(`${base}${path}`, {
      ...options,
      headers,
      credentials: "include",
    });
  } catch {
    throw networkError();
  }

  if (res.status === 204) return undefined as T;

  const body = await parseBody(res);

  if (!res.ok) {
    const code = serverErrorCode(body);
    if (res.status === 401 && code !== "current password required") {
      clearSessionToken();
    }
    throw apiErrorFromResponse(res.status, code);
  }

  return body as T;
}

async function fetchBlob(
  path: string,
  fallbackName: string,
): Promise<{ blob: Blob; filename: string }> {
  const headers = new Headers();
  headers.set("Accept", "application/zip, text/markdown;q=0.9, application/json;q=0.1");
  authHeaders(headers, true);
  const base = apiBase("app");
  let res: Response;
  try {
    res = await fetch(`${base}${path}`, { headers, credentials: "include" });
  } catch {
    throw networkError();
  }
  if (!res.ok) {
    let code: string | undefined;
    try {
      code = serverErrorCode(await parseBody(res));
    } catch {
      /* status is enough */
    }
    if (res.status === 401 && code !== "current password required") {
      clearSessionToken();
    }
    throw apiErrorFromResponse(res.status, code);
  }
  const blob = await res.blob();
  return {
    blob,
    filename: filenameFromDisposition(res.headers.get("Content-Disposition")) || fallbackName,
  };
}

async function storeAuth(res: AuthResponse): Promise<AuthResponse> {
  if (res.token) setSessionToken(res.token);
  return res;
}

export async function reportAuthProbe(probe: Record<string, unknown>) {
  try {
    await api("/api/auth/probe", {
      method: "POST",
      body: JSON.stringify(probe),
    }, { auth: false, api: "telegram" });
  } catch {
    /* logging only */
  }
}

export async function authTelegramLink(linkToken: string, probe?: Record<string, unknown>) {
  return storeAuth(
    await api<AuthResponse>(
      "/api/auth/telegram",
      {
        method: "POST",
        body: JSON.stringify({ link_token: linkToken, probe }),
      },
      { auth: false, api: "telegram" },
    ),
  );
}

export async function authTelegramInitData(initData: string, probe?: Record<string, unknown>) {
  return storeAuth(
    await api<AuthResponse>(
      "/api/auth/telegram",
      { method: "POST", body: JSON.stringify({ init_data: initData, probe }) },
      { auth: false, api: "telegram" },
    ),
  );
}

export async function authTelegramWidget(widget: TelegramWidgetPayload) {
  return storeAuth(
    await api<AuthResponse>(
      "/api/auth/telegram",
      { method: "POST", body: JSON.stringify({ widget }) },
      { auth: false, api: "telegram" },
    ),
  );
}

export async function authLogin(username: string, password: string) {
  return storeAuth(
    await api<AuthResponse>(
      "/api/auth/login",
      { method: "POST", body: JSON.stringify({ username, password }) },
      { auth: false },
    ),
  );
}

export async function authRequestPasswordReset(username: string) {
  await api(
    "/api/auth/password-reset",
    { method: "POST", body: JSON.stringify({ username }) },
    { auth: false, api: "telegram" },
  );
}

export async function authConfirmPasswordReset(
  username: string,
  code: string,
  password: string,
) {
  return storeAuth(
    await api<AuthResponse>(
      "/api/auth/password-reset/confirm",
      {
        method: "POST",
        body: JSON.stringify({ username, code, password }),
      },
      { auth: false },
    ),
  );
}

export async function authDev() {
  return storeAuth(
    await api<AuthResponse>("/api/auth/dev", { method: "POST" }, { auth: false }),
  );
}

export async function authLogout() {
  try {
    const calls = [
      api("/api/auth/logout", { method: "POST" }, { auth: false }),
    ];
    if (TELEGRAM_API_URL !== APP_API_URL) {
      calls.push(
        api(
          "/api/auth/logout",
          { method: "POST" },
          { auth: false, api: "telegram" },
        ),
      );
    }
    await Promise.all(calls);
  } finally {
    clearSessionToken();
  }
}

export const client = {
  me: () => api<Me>("/api/me"),
  setCredentials: (body: {
    username: string;
    password: string;
    current_password?: string;
  }) =>
    api<Me>("/api/me/credentials", {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  requestPasswordReset: () =>
    api("/api/me/password-reset", { method: "POST" }, { api: "telegram" }),
  confirmPasswordReset: (code: string, password: string) =>
    api<Me>("/api/me/password-reset/confirm", {
      method: "POST",
      body: JSON.stringify({ code, password }),
    }),
  listNotes: () => api<Note[]>("/api/notes"),
  getNote: (id: string) => api<Note>(`/api/notes/${id}`),
  createNote: (title: string, body = "", workspaceId?: string | null) =>
    api<Note>("/api/notes", {
      method: "POST",
      body: JSON.stringify({
        title,
        body,
        workspace_id: workspaceId || undefined,
      }),
    }),
  updateNote: (id: string, title: string, body: string) =>
    api<Note>(`/api/notes/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ title, body }),
    }),
  moveNote: (id: string, workspaceId: string | null) =>
    api<Note>(`/api/notes/${id}/workspace`, {
      method: "PATCH",
      body: JSON.stringify({ workspace_id: workspaceId }),
    }),
  deleteNote: (id: string) =>
    api<void>(`/api/notes/${id}`, { method: "DELETE" }),
  listGraph: (parentId?: string | null) =>
    api<GraphPayload>(
      `/api/graph${parentId ? `?parent_id=${encodeURIComponent(parentId)}` : ""}`,
    ),
  listWorkspaces: () => api<Workspace[]>("/api/workspaces"),
  getWorkspace: (id: string) => api<Workspace>(`/api/workspaces/${id}`),
  createWorkspace: (title: string, parentId?: string | null) =>
    api<Workspace>("/api/workspaces", {
      method: "POST",
      body: JSON.stringify({
        title,
        parent_id: parentId || undefined,
      }),
    }),
  updateWorkspace: (
    id: string,
    patch: { title?: string; parent_id?: string | null },
  ) =>
    api<Workspace>(`/api/workspaces/${id}`, {
      method: "PATCH",
      body: JSON.stringify(patch),
    }),
  deleteWorkspace: (id: string) =>
    api<void>(`/api/workspaces/${id}`, { method: "DELETE" }),
  exportWorkspace: async (id: string, title?: string) => {
    const { blob, filename } = await fetchBlob(
      `/api/workspaces/${id}/export`,
      `${title || "Workspace"}.zip`,
    );
    return saveFile(blob, filename);
  },
  exportNote: async (id: string, title?: string) => {
    const { blob, filename } = await fetchBlob(
      `/api/notes/${id}/export`,
      `${title || "Untitled"}.md`,
    );
    return saveFile(blob, filename);
  },
  listChecklists: () => api<Checklist[]>("/api/checklists"),
  getChecklist: (id: string) => api<Checklist>(`/api/checklists/${id}`),
  createChecklist: (input: ChecklistInput) =>
    api<Checklist>("/api/checklists", {
      method: "POST",
      body: JSON.stringify(input),
    }),
  moveChecklist: (id: string, workspaceId: string | null) =>
    api<Checklist>(`/api/checklists/${id}/workspace`, {
      method: "PATCH",
      body: JSON.stringify({ workspace_id: workspaceId }),
    }),
  updateChecklist: (id: string, input: ChecklistInput) =>
    api<Checklist>(`/api/checklists/${id}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    }),
  deleteChecklist: (id: string, scope?: ApplyScope) =>
    api<void>(
      `/api/checklists/${id}${scope ? `?scope=${encodeURIComponent(scope)}` : ""}`,
      { method: "DELETE" },
    ),
  deleteChecklists: (ids: string[], scope?: ApplyScope) =>
    api<{ deleted: number }>("/api/checklists/bulk-delete", {
      method: "POST",
      body: JSON.stringify({ ids, scope }),
    }),
  restoreSeriesDay: (id: string, date: string) =>
    api<Checklist>(`/api/checklists/${id}/restore-day`, {
      method: "POST",
      body: JSON.stringify({ date }),
    }),
  addItem: (checklistId: string, input: ItemInput & { text: string }) =>
    api<ChecklistItem>(`/api/checklists/${checklistId}/items`, {
      method: "POST",
      body: JSON.stringify(input),
    }),
  reorderItems: (
    checklistId: string,
    itemIds: string[],
    scope?: ApplyScope,
  ) =>
    api<ChecklistItem[]>(`/api/checklists/${checklistId}/items/reorder`, {
      method: "POST",
      body: JSON.stringify({ item_ids: itemIds, apply_scope: scope }),
    }),
  updateItem: (checklistId: string, itemId: string, patch: ItemInput) =>
    api<ChecklistItem>(`/api/checklists/${checklistId}/items/${itemId}`, {
      method: "PATCH",
      body: JSON.stringify(patch),
    }),
  deleteItem: (checklistId: string, itemId: string, scope?: ApplyScope) =>
    api<void>(
      `/api/checklists/${checklistId}/items/${itemId}${
        scope ? `?scope=${encodeURIComponent(scope)}` : ""
      }`,
      { method: "DELETE" },
    ),
};
