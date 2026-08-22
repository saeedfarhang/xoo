export type View =
  | { kind: "graph"; workspaceId: string | null }
  | { kind: "note"; id: string | "new"; returnTo: string | null }
  | { kind: "checklist"; id: string | "new"; returnTo: string | null };
