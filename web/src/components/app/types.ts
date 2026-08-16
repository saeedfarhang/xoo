export type Tab = "notes" | "checklists";

export type View =
  | { kind: "list" }
  | { kind: "note"; id: string | "new" }
  | { kind: "checklist"; id: string | "new" };
