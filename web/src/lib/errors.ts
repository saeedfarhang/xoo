/** User-facing copy. Never pass server, network, or parse details through. */

export type ErrorAction =
  | "load"
  | "save"
  | "delete"
  | "export"
  | "signIn"
  | "telegram"
  | "credentials"
  | "add"
  | "update"
  | "reorder"
  | "restore"
  | "move"
  | "create"
  | "reset";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  /** True when the copy is specific enough not to replace with an action fallback. */
  readonly specific: boolean;

  constructor(status: number, code: string, message: string, specific: boolean) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.specific = specific;
  }
}

const AUTH_CODES = new Set([
  "invalid session",
  "missing auth",
  "invalid telegram auth",
  "telegram login expired",
  "telegram auth unavailable",
  "invalid dev user",
  "unauthorized",
]);

const SPECIFIC: Record<string, string> = {
  "invalid credentials":
    "That username or password doesn’t match.",
  "too many attempts":
    "Too many tries. Wait a minute, then try again.",
  "telegram login expired":
    "Telegram sign-in expired. Open Biblique from the bot again.",
  "invalid telegram auth":
    "We couldn’t sign you in with Telegram. Open Biblique from the bot and try again.",
  "telegram auth unavailable":
    "Telegram sign-in isn’t available right now. Try again in a moment.",
  "invalid session": "Your session expired. Sign in again to continue.",
  "missing auth": "Your session expired. Sign in again to continue.",
  "invalid dev user": "Your session expired. Sign in again to continue.",
  unauthorized: "Your session expired. Sign in again to continue.",
  "username taken": "That username is already taken.",
  "current password required":
    "Enter your current password to make this change.",
  "password must be at least 8 characters":
    "Use at least 8 characters for your password.",
  "weak password": "Use at least 8 characters for your password.",
  "username must be 3–32 chars: a-z, 0-9, underscore":
    "Usernames are 3–32 characters: letters, numbers, and underscores.",
  "invalid username":
    "Usernames are 3–32 characters: letters, numbers, and underscores.",
  "cannot move a workspace into itself":
    "A workspace can’t be moved into itself.",
  "invalid workspace": "That workspace isn’t available.",
  "invalid parent_id": "That workspace isn’t available.",
  "text required": "Add some text first.",
  "ids required": "Select at least one list.",
  "too many ids": "That’s too many lists at once. Select fewer and try again.",
  "note not found": "This note isn’t here anymore.",
  "checklist not found": "This list isn’t here anymore.",
  "item not found": "That item isn’t here anymore.",
  "not found": "This isn’t here anymore.",
  "invalid title": "Enter a name for this workspace.",
  "not a repeating series":
    "This list doesn’t repeat, so there’s no skipped day to restore.",
  "date required": "That day isn’t available to restore.",
  "invalid date": "That day isn’t available to restore.",
  "missing series": "This list isn’t part of a series.",
  "item_ids required": "Couldn’t reorder. Refresh the list and try again.",
  "item_ids must include every item":
    "Couldn’t reorder. Refresh the list and try again.",
  "unknown item": "Couldn’t reorder. Refresh the list and try again.",
  "duplicate item": "Couldn’t reorder. Refresh the list and try again.",
  "init_data, link_token, or widget required":
    "We couldn’t sign you in with Telegram. Open Biblique from the bot and try again.",
  "invalid reset code":
    "That code doesn’t match, or it expired. Request a new one.",
};

const ACTION: Record<ErrorAction, string> = {
  load: "Couldn’t load this. Try again.",
  save: "Couldn’t save your changes. Try again.",
  delete: "Couldn’t delete this. Try again.",
  export: "Couldn’t export. Try again.",
  signIn: "Couldn’t sign you in. Try again.",
  telegram:
    "Couldn’t sign in with Telegram. Open Biblique from the bot and try again.",
  credentials: "Couldn’t save your backup login. Try again.",
  add: "Couldn’t add that item. Try again.",
  update: "Couldn’t update this. Try again.",
  reorder: "Couldn’t reorder. Try again.",
  restore: "Couldn’t restore that day. Try again.",
  move: "Couldn’t move this. Try again.",
  create: "Couldn’t create this. Try again.",
  reset: "Couldn’t reset your password. Try again.",
};

const NETWORK: Record<ErrorAction | "default", string> = {
  load: "Couldn’t load this. Check your connection and try again.",
  save: "Couldn’t save. Check your connection and try again.",
  delete: "Couldn’t delete this. Check your connection and try again.",
  export: "Couldn’t export. Check your connection and try again.",
  signIn: "Couldn’t sign you in. Check your connection and try again.",
  telegram:
    "Couldn’t reach Telegram sign-in. Check your connection and try again.",
  credentials:
    "Couldn’t save your backup login. Check your connection and try again.",
  add: "Couldn’t add that item. Check your connection and try again.",
  update: "Couldn’t update this. Check your connection and try again.",
  reorder: "Couldn’t reorder. Check your connection and try again.",
  restore: "Couldn’t restore that day. Check your connection and try again.",
  move: "Couldn’t move this. Check your connection and try again.",
  create: "Couldn’t create this. Check your connection and try again.",
  reset: "Couldn’t reset your password. Check your connection and try again.",
  default:
    "You’re offline, or Biblique can’t be reached. Check your connection and try again.",
};

function statusMessage(status: number): string {
  if (status === 0) return NETWORK.default;
  if (status === 401) return SPECIFIC["invalid session"];
  if (status === 403) return "You don’t have access to this.";
  if (status === 404) return SPECIFIC["not found"];
  if (status === 409) return "That already exists.";
  if (status === 429) return SPECIFIC["too many attempts"];
  if (status === 503) return "Biblique is taking a short break. Try again in a moment.";
  if (status >= 500) return "Something went wrong on our side. Try again.";
  if (status >= 400) return "That didn’t work. Check what you entered and try again.";
  return ACTION.save;
}

function lookupSpecific(raw: string): string | undefined {
  const key = raw.trim().toLowerCase();
  if (SPECIFIC[key]) return SPECIFIC[key];
  if (key.includes("password must be at least")) {
    return SPECIFIC["password must be at least 8 characters"];
  }
  if (key.includes("username must be")) {
    return SPECIFIC["username must be 3–32 chars: a-z, 0-9, underscore"];
  }
  if (key.includes("cannot move a workspace")) {
    return SPECIFIC["cannot move a workspace into itself"];
  }
  return undefined;
}

export function apiErrorFromResponse(status: number, raw?: string): ApiError {
  const code = (raw || "").trim().toLowerCase();
  const specificCopy = raw ? lookupSpecific(raw) : undefined;
  if (specificCopy) {
    return new ApiError(status, code || String(status), specificCopy, true);
  }
  return new ApiError(status, code || String(status), statusMessage(status), false);
}

export function networkError(): ApiError {
  return new ApiError(0, "network", NETWORK.default, false);
}

export function isAuthError(error: unknown): boolean {
  if (error instanceof ApiError) {
    if (error.code === "current password required") return false;
    return error.status === 401 || AUTH_CODES.has(error.code);
  }
  return false;
}

export function userMessage(error: unknown, action?: ErrorAction): string {
  if (error instanceof ApiError) {
    if (error.status === 0) {
      return (action && NETWORK[action]) || NETWORK.default;
    }
    if (error.specific) return error.message;
    if (action) return ACTION[action];
    return error.message;
  }
  if (action) return ACTION[action];
  return "Something went wrong. Try again.";
}
