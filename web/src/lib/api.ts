export type Note = {
  id: string;
  user_id: number;
  title: string;
  body: string;
  created_at: string;
  updated_at: string;
};

export type RepeatRule = "none" | "daily" | "weekly" | "weekdays";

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

export type NotifyOffset = "at_due" | "15m" | "1h" | "1d";

export type Checklist = {
  id: string;
  user_id: number;
  title: string;
  due_date?: string | null;
  due_time?: string | null;
  series_id?: string | null;
  template_id?: string | null;
  occurrence_date?: string | null;
  repeat_rule: RepeatRule;
  repeat_weekdays?: number[];
  repeat_horizon: number;
  notify_enabled: boolean;
  notify_offsets?: NotifyOffset[];
  notify_tz: string;
  items?: ChecklistItem[];
  created_at: string;
  updated_at: string;
};

export type ChecklistInput = {
  title?: string;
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
};

export type ItemInput = {
  text?: string;
  done?: boolean;
  due_date?: string | null;
  due_time?: string | null;
  clear_due_date?: boolean;
  clear_due_time?: boolean;
};

/** Same-origin proxy (see next.config.ts rewrites) unless overridden. */
const API_URL = (process.env.NEXT_PUBLIC_API_URL || "/backend").replace(
  /\/$/,
  "",
);
const DEV_MODE = process.env.NEXT_PUBLIC_DEV_MODE === "true";

function getInitData(): string {
  if (typeof window === "undefined") return "";
  const tg = (
    window as unknown as { Telegram?: { WebApp?: { initData?: string } } }
  ).Telegram?.WebApp;
  return tg?.initData || "";
}

async function parseBody(res: Response): Promise<unknown> {
  const text = await res.text();
  if (!text) return undefined;
  const trimmed = text.trim();
  if (!trimmed) return undefined;
  if (trimmed.startsWith("<") || trimmed.startsWith("<!")) {
    throw new Error(
      `API returned HTML instead of JSON (${res.status}). Is the Go server running?`,
    );
  }
  try {
    return JSON.parse(trimmed) as unknown;
  } catch {
    throw new Error(
      `Invalid JSON from API (${res.status}): ${trimmed.slice(0, 80)}`,
    );
  }
}

async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set("Content-Type", "application/json");
  headers.set("Accept", "application/json");
  const initData = getInitData();
  if (initData) {
    headers.set("Authorization", `tma ${initData}`);
  } else if (DEV_MODE) {
    headers.set("X-Dev-User-Id", "1");
  }

  let res: Response;
  try {
    res = await fetch(`${API_URL}${path}`, {
      ...options,
      headers,
    });
  } catch {
    throw new Error(
      `Cannot reach API at ${API_URL}. Start the Go server (go run ./cmd/watch).`,
    );
  }

  if (res.status === 204) return undefined as T;

  const body = await parseBody(res);

  if (!res.ok) {
    const message =
      body &&
      typeof body === "object" &&
      "error" in body &&
      typeof (body as { error: unknown }).error === "string"
        ? (body as { error: string }).error
        : res.statusText || `Request failed (${res.status})`;
    throw new Error(message);
  }

  return body as T;
}

export const client = {
  me: () =>
    api<{ id: number; first_name: string; username: string }>("/api/me"),
  listNotes: () => api<Note[]>("/api/notes"),
  getNote: (id: string) => api<Note>(`/api/notes/${id}`),
  createNote: (title: string, body = "") =>
    api<Note>("/api/notes", {
      method: "POST",
      body: JSON.stringify({ title, body }),
    }),
  updateNote: (id: string, title: string, body: string) =>
    api<Note>(`/api/notes/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ title, body }),
    }),
  deleteNote: (id: string) =>
    api<void>(`/api/notes/${id}`, { method: "DELETE" }),
  listChecklists: () => api<Checklist[]>("/api/checklists"),
  getChecklist: (id: string) => api<Checklist>(`/api/checklists/${id}`),
  createChecklist: (input: ChecklistInput) =>
    api<Checklist>("/api/checklists", {
      method: "POST",
      body: JSON.stringify(input),
    }),
  updateChecklist: (id: string, input: ChecklistInput) =>
    api<Checklist>(`/api/checklists/${id}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    }),
  deleteChecklist: (id: string) =>
    api<void>(`/api/checklists/${id}`, { method: "DELETE" }),
  deleteChecklists: (ids: string[]) =>
    api<{ deleted: number }>("/api/checklists/bulk-delete", {
      method: "POST",
      body: JSON.stringify({ ids }),
    }),
  addItem: (checklistId: string, input: ItemInput & { text: string }) =>
    api<ChecklistItem>(`/api/checklists/${checklistId}/items`, {
      method: "POST",
      body: JSON.stringify(input),
    }),
  updateItem: (checklistId: string, itemId: string, patch: ItemInput) =>
    api<ChecklistItem>(`/api/checklists/${checklistId}/items/${itemId}`, {
      method: "PATCH",
      body: JSON.stringify(patch),
    }),
  deleteItem: (checklistId: string, itemId: string) =>
    api<void>(`/api/checklists/${checklistId}/items/${itemId}`, {
      method: "DELETE",
    }),
};
