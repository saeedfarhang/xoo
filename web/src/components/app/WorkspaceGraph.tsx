"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ActionSheet, type SheetAction } from "@/components/ActionSheet";
import type { GraphItem, GraphPayload, Workspace } from "@/lib/api";
import { hapticImpact, hapticSelect } from "@/lib/telegram";
import { localToday } from "./format";
import { PlusIcon } from "./icons";
import styles from "../AppShell.module.css";

type NodeKind = "workspace" | "note" | "checklist";

type GraphNode = {
  id: string;
  kind: NodeKind;
  title: string;
  count: number;
  x: number;
  y: number;
  size: number;
  idle: boolean;
};

type SheetKind = "create" | "node" | "move" | "delete" | "export" | null;

type Vec = { x: number; y: number };

function hashStr(s: string): number {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) {
    h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  }
  return h >>> 0;
}

function clamp(n: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, n));
}

function checklistDueToday(c: GraphItem): boolean {
  const today = localToday();
  if (c.occurrence_date === today) return true;
  if (!c.series_id && c.due_date === today) return true;
  return false;
}

function layoutNodes(graph: GraphPayload): GraphNode[] {
  const raw: Omit<GraphNode, "x" | "y">[] = [
    ...graph.workspaces.map((w) => {
      const count =
        w.child_workspace_count + w.note_count + w.checklist_count;
      return {
        id: w.id,
        kind: "workspace" as const,
        title: w.title || "Workspace",
        count,
        size: 34 + Math.min(26, count * 3),
        idle: false,
      };
    }),
    ...graph.notes.map((n) => ({
      id: n.id,
      kind: "note" as const,
      title: n.title || "Untitled",
      count: 0,
      size: 18,
      idle: false,
    })),
    ...graph.checklists.map((c) => ({
      id: c.id,
      kind: "checklist" as const,
      title: c.title || "Checklist",
      count: 0,
      size: 18,
      idle: !checklistDueToday(c),
    })),
  ];
  const n = raw.length;
  if (n === 0) return [];
  const golden = Math.PI * (3 - Math.sqrt(5));
  const seed = hashStr(raw.map((r) => r.id).join("|")) / 0xffffffff;
  return raw.map((node, i) => {
    const a = i * golden + seed * Math.PI * 2;
    const r = n === 1 ? 0 : Math.sqrt((i + 0.6) / n) * 0.38;
    return {
      ...node,
      x: 0.5 + r * Math.cos(a),
      y: 0.5 + r * Math.sin(a),
    };
  });
}

function descendantIds(all: Workspace[], id: string): Set<string> {
  const kids = new Map<string, string[]>();
  for (const w of all) {
    const p = w.parent_id || "";
    const list = kids.get(p) || [];
    list.push(w.id);
    kids.set(p, list);
  }
  const out = new Set<string>();
  const walk = (cur: string) => {
    for (const c of kids.get(cur) || []) {
      if (out.has(c)) continue;
      out.add(c);
      walk(c);
    }
  };
  walk(id);
  return out;
}

function screenDotSize(base: number, k: number, hovered: boolean): number {
  const isWs = base >= 30;
  let s = clamp(base * k ** 0.4, isWs ? 22 : 16, isWs ? 72 : 56);
  if (hovered) s *= 1.12;
  return s;
}

function hoverPads(
  nodes: GraphNode[],
  hoverId: string | null,
  k: number,
  worldW: number,
  worldH: number,
  screenSize: (id: string) => number,
): Map<string, Vec> {
  const out = new Map<string, Vec>();
  if (!hoverId || worldW < 8 || worldH < 8) return out;
  const hovered = nodes.find((n) => n.id === hoverId);
  if (!hovered) return out;
  const hoverR = screenSize(hovered.id) / 2;
  for (const node of nodes) {
    if (node.id === hoverId) {
      out.set(node.id, { x: 0, y: 0 });
      continue;
    }
    const dxS = (node.x - hovered.x) * worldW * k;
    const dyS = (node.y - hovered.y) * worldH * k;
    const dist = Math.hypot(dxS, dyS);
    const need = 72 + hoverR + screenSize(node.id) / 2;
    if (dist < 0.001 || dist >= need) {
      out.set(node.id, { x: 0, y: 0 });
      continue;
    }
    const push = (need - dist) / dist;
    out.set(node.id, { x: (dxS * push) / k, y: (dyS * push) / k });
  }
  return out;
}

export function WorkspaceGraph({
  graph,
  allWorkspaces,
  onOpenWorkspace,
  onOpenNote,
  onOpenChecklist,
  onCreateWorkspace,
  onRenameWorkspace,
  onExportWorkspace,
  onExportNote,
  onCreateNote,
  onCreateChecklist,
  onMoveWorkspace,
  onMoveNote,
  onMoveChecklist,
  onDeleteWorkspace,
  onDeleteNote,
  onDeleteChecklist,
}: {
  graph: GraphPayload;
  allWorkspaces: Workspace[];
  onOpenWorkspace: (id: string) => void;
  onOpenNote: (id: string) => void;
  onOpenChecklist: (id: string) => void;
  onCreateWorkspace: (title: string) => void;
  onRenameWorkspace: (id: string, title: string) => void;
  onExportWorkspace: (id: string) => void;
  onExportNote: (id: string) => void;
  onCreateNote: () => void;
  onCreateChecklist: () => void;
  onMoveWorkspace: (id: string, parentId: string | null) => void;
  onMoveNote: (id: string, workspaceId: string | null) => void;
  onMoveChecklist: (id: string, workspaceId: string | null) => void;
  onDeleteWorkspace: (id: string) => void;
  onDeleteNote: (id: string) => void;
  onDeleteChecklist: (id: string) => void;
}) {
  const stageRef = useRef<HTMLDivElement>(null);
  const worldRef = useRef<HTMLDivElement>(null);
  const nodes = useMemo(() => layoutNodes(graph), [graph]);
  const [tx, setTx] = useState({ x: 0, y: 0, k: 1 });
  const txRef = useRef(tx);
  txRef.current = tx;
  const [hoverId, setHoverId] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const [sheet, setSheet] = useState<SheetKind>(null);
  const [focus, setFocus] = useState<{
    id: string;
    kind: NodeKind;
    title: string;
  } | null>(null);
  const [nameKind, setNameKind] = useState<"create" | "rename" | null>(null);
  const [name, setName] = useState("");
  const reduceMotion = useRef(false);
  const padsRef = useRef(new Map<string, Vec>());

  useEffect(() => {
    reduceMotion.current = window.matchMedia(
      "(prefers-reduced-motion: reduce)",
    ).matches;
  }, []);

  useEffect(() => {
    if (reduceMotion.current) return;
    let raf = 0;
    const loop = () => {
      setTick(performance.now());
      raf = requestAnimationFrame(loop);
    };
    raf = requestAnimationFrame(loop);
    return () => cancelAnimationFrame(raf);
  }, []);

  useEffect(() => {
    setTx({ x: 0, y: 0, k: 1 });
  }, [graph.current?.id]);

  const pointers = useRef(new Map<number, { x: number; y: number }>());
  const pan = useRef<{
    x: number;
    y: number;
    tx: number;
    ty: number;
    moved: boolean;
  } | null>(null);
  const pinch = useRef<{ dist: number; k: number } | null>(null);
  const longTimer = useRef<number | null>(null);
  const longFired = useRef(false);

  const clearLong = () => {
    if (longTimer.current) {
      window.clearTimeout(longTimer.current);
      longTimer.current = null;
    }
  };

  const zoomAt = useCallback((cx: number, cy: number, nextK: number) => {
    const stage = stageRef.current;
    if (!stage) return;
    const box = stage.getBoundingClientRect();
    const px = cx - box.left;
    const py = cy - box.top;
    const cur = txRef.current;
    const k = Math.min(3.2, Math.max(0.55, nextK));
    const x = px - ((px - cur.x) * k) / cur.k;
    const y = py - ((py - cur.y) * k) / cur.k;
    setTx({ x, y, k });
  }, []);

  useEffect(() => {
    const el = stageRef.current;
    if (!el) return;
    const onNativeWheel = (e: WheelEvent) => {
      e.preventDefault();
      const factor = e.deltaY > 0 ? 0.92 : 1.08;
      zoomAt(e.clientX, e.clientY, txRef.current.k * factor);
    };
    el.addEventListener("wheel", onNativeWheel, { passive: false });
    return () => el.removeEventListener("wheel", onNativeWheel);
  }, [zoomAt]);

  const onPointerDown = (e: React.PointerEvent, node?: GraphNode) => {
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    longFired.current = false;
    if (node) setHoverId(node.id);
    if (pointers.current.size === 1) {
      pan.current = {
        x: e.clientX,
        y: e.clientY,
        tx: txRef.current.x,
        ty: txRef.current.y,
        moved: false,
      };
      if (node) {
        clearLong();
        longTimer.current = window.setTimeout(() => {
          longFired.current = true;
          hapticImpact("medium");
          setFocus({ id: node.id, kind: node.kind, title: node.title });
          setSheet("node");
        }, 480);
      }
    } else if (pointers.current.size === 2) {
      clearLong();
      const pts = [...pointers.current.values()];
      const dx = pts[0].x - pts[1].x;
      const dy = pts[0].y - pts[1].y;
      pinch.current = {
        dist: Math.hypot(dx, dy) || 1,
        k: txRef.current.k,
      };
      pan.current = null;
    }
  };

  const onPointerMove = (e: React.PointerEvent) => {
    if (!pointers.current.has(e.pointerId)) return;
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pinch.current && pointers.current.size >= 2) {
      const pts = [...pointers.current.values()];
      const dx = pts[0].x - pts[1].x;
      const dy = pts[0].y - pts[1].y;
      const dist = Math.hypot(dx, dy) || 1;
      const midX = (pts[0].x + pts[1].x) / 2;
      const midY = (pts[0].y + pts[1].y) / 2;
      zoomAt(midX, midY, pinch.current.k * (dist / pinch.current.dist));
      return;
    }
    const p = pan.current;
    if (!p) return;
    const dx = e.clientX - p.x;
    const dy = e.clientY - p.y;
    if (Math.hypot(dx, dy) > 8) {
      p.moved = true;
      clearLong();
    }
    if (p.moved) {
      setTx((t) => ({ ...t, x: p.tx + dx, y: p.ty + dy }));
    }
  };

  const onPointerUp = (e: React.PointerEvent, node?: GraphNode) => {
    pointers.current.delete(e.pointerId);
    if (pointers.current.size < 2) pinch.current = null;
    const p = pan.current;
    const moved = p?.moved;
    const fired = longFired.current;
    pan.current = pointers.current.size === 0 ? null : pan.current;
    clearLong();
    if (e.pointerType !== "mouse") setHoverId(null);
    if (node && !moved && !fired) {
      hapticSelect();
      if (node.kind === "workspace") onOpenWorkspace(node.id);
      else if (node.kind === "note") onOpenNote(node.id);
      else onOpenChecklist(node.id);
    }
  };

  const empty = nodes.length === 0;
  const moveOutId = graph.current?.parent_id ?? null;
  const k = tx.k;
  const worldW = worldRef.current?.offsetWidth || 1;
  const worldH = worldRef.current?.offsetHeight || 1;
  const sizeOf = (id: string, hovered: boolean) => {
    const node = nodes.find((n) => n.id === id);
    return screenDotSize(node?.size ?? 18, k, hovered);
  };
  const targets = hoverPads(
    nodes,
    hoverId,
    k,
    worldW,
    worldH,
    (id) => sizeOf(id, id === hoverId),
  );
  const padT = reduceMotion.current ? 1 : 0.2;

  const nodeActions = useMemo((): SheetAction[] => {
    if (!focus) return [];
    return [
      { id: "open", label: "Open" },
      ...(focus.kind === "workspace"
        ? [{ id: "rename", label: "Rename" }]
        : []),
      ...(focus.kind === "workspace"
        ? [
            {
              id: "export",
              label: "Export folder",
              hint: "Notes as Markdown. Checklists aren’t included.",
            },
          ]
        : focus.kind === "note"
          ? [
              {
                id: "export",
                label: "Export note",
                hint: "Save as a .md file",
              },
            ]
          : []),
      { id: "move", label: "Move…" },
      {
        id: "delete",
        label: focus.kind === "workspace" ? "Delete workspace" : "Delete",
        danger: true,
        hint:
          focus.kind === "workspace"
            ? "Items and folders move up one level."
            : undefined,
      },
    ];
  }, [focus]);

  const moveActions = useMemo((): SheetAction[] => {
    if (!focus) return [];
    const blocked =
      focus.kind === "workspace"
        ? new Set([focus.id, ...descendantIds(allWorkspaces, focus.id)])
        : new Set<string>();
    const actions: SheetAction[] = [
      {
        id: "root",
        label: graph.current ? "Move out" : "Unfiled",
        hint: graph.current
          ? "Up to the parent space"
          : "Keep on the root graph",
      },
    ];
    for (const w of graph.workspaces) {
      if (blocked.has(w.id) || (focus.kind === "workspace" && w.id === focus.id)) {
        continue;
      }
      actions.push({
        id: w.id,
        label: w.title || "Workspace",
        hint: "Into this workspace",
      });
    }
    for (const w of allWorkspaces) {
      if (blocked.has(w.id)) continue;
      if (graph.workspaces.some((g) => g.id === w.id)) continue;
      if (graph.current && w.id === graph.current.id) continue;
      actions.push({
        id: w.id,
        label: w.title || "Workspace",
        hint: "Another workspace",
      });
    }
    return actions;
  }, [allWorkspaces, focus, graph]);

  const onPickSheet = (id: string) => {
    if (sheet === "create") {
      setSheet(null);
      if (id === "workspace") {
        setName("");
        setNameKind("create");
      } else if (id === "note") onCreateNote();
      else if (id === "checklist") onCreateChecklist();
      return;
    }
    if (sheet === "node" && focus) {
      setSheet(null);
      if (id === "open") {
        if (focus.kind === "workspace") onOpenWorkspace(focus.id);
        else if (focus.kind === "note") onOpenNote(focus.id);
        else onOpenChecklist(focus.id);
      } else if (id === "rename" && focus.kind === "workspace") {
        setName(focus.title);
        setNameKind("rename");
      } else if (id === "export") {
        if (focus.kind === "workspace") setSheet("export");
        else if (focus.kind === "note") onExportNote(focus.id);
      } else if (id === "move") setSheet("move");
      else if (id === "delete") setSheet("delete");
      return;
    }
    if (sheet === "move" && focus) {
      setSheet(null);
      const target = id === "root" ? moveOutId : id;
      if (focus.kind === "workspace") onMoveWorkspace(focus.id, target);
      else if (focus.kind === "note") onMoveNote(focus.id, target);
      else onMoveChecklist(focus.id, target);
      return;
    }
    if (sheet === "delete" && focus) {
      setSheet(null);
      if (id !== "confirm") return;
      if (focus.kind === "workspace") onDeleteWorkspace(focus.id);
      else if (focus.kind === "note") onDeleteNote(focus.id);
      else onDeleteChecklist(focus.id);
    }
    if (sheet === "export" && focus?.kind === "workspace") {
      setSheet(null);
      if (id === "confirm") onExportWorkspace(focus.id);
    }
  };

  return (
    <div className={styles.graphWrap}>
      <div
        ref={stageRef}
        className={styles.graphStage}
        onPointerDown={(e) => onPointerDown(e)}
        onPointerMove={onPointerMove}
        onPointerUp={(e) => onPointerUp(e)}
        onPointerCancel={(e) => onPointerUp(e)}
      >
        <div
          ref={worldRef}
          className={styles.graphWorld}
          style={{
            transform: `translate(${tx.x}px, ${tx.y}px) scale(${tx.k})`,
          }}
        >
          {nodes.map((node) => {
            const hovered = hoverId === node.id;
            const screen = screenDotSize(node.size, k, hovered);
            const cssSize = screen / k;
            const hit = Math.max(cssSize, 44 / k);
            const drift = reduceMotion.current
              ? 0
              : Math.sin(tick / 1400 + hashStr(node.id) / 1000) * 6;
            const driftY = reduceMotion.current
              ? 0
              : Math.cos(tick / 1600 + hashStr(node.id) / 800) * 5;
            const target = targets.get(node.id) || { x: 0, y: 0 };
            const prev = padsRef.current.get(node.id) || { x: 0, y: 0 };
            const pad = {
              x: prev.x + (target.x - prev.x) * padT,
              y: prev.y + (target.y - prev.y) * padT,
            };
            padsRef.current.set(node.id, pad);
            const showLabel =
              node.kind === "workspace" || k > 1.15 || hovered;
            const discClass = [
              styles.graphDisc,
              styles[`graphNode_${node.kind}`],
              node.idle ? styles.graphNode_idle : "",
            ]
              .filter(Boolean)
              .join(" ");
            return (
              <button
                key={`${node.kind}-${node.id}`}
                type="button"
                className={styles.graphNode}
                style={{
                  left: `${node.x * 100}%`,
                  top: `${node.y * 100}%`,
                  width: hit,
                  height: hit,
                  zIndex: hovered ? 3 : 1,
                  transform: `translate(-50%, -50%) translate(${drift + pad.x}px, ${driftY + pad.y}px)`,
                }}
                aria-label={node.title}
                onPointerDown={(e) => {
                  e.stopPropagation();
                  onPointerDown(e, node);
                }}
                onPointerMove={onPointerMove}
                onPointerUp={(e) => {
                  e.stopPropagation();
                  onPointerUp(e, node);
                }}
                onPointerCancel={(e) => {
                  e.stopPropagation();
                  onPointerUp(e, node);
                }}
                onMouseEnter={() => setHoverId(node.id)}
                onMouseLeave={() =>
                  setHoverId((id) => (id === node.id ? null : id))
                }
              >
                <span
                  className={discClass}
                  style={{ width: cssSize, height: cssSize }}
                />
                {showLabel ? (
                  <span
                    className={styles.graphLabel}
                    style={{
                      top: `calc(50% + ${cssSize / 2 + 6 / k}px)`,
                      transform: `translateX(-50%) scale(${1 / k})`,
                    }}
                  >
                    {node.title}
                  </span>
                ) : null}
              </button>
            );
          })}
        </div>
        {empty ? (
          <div className={styles.graphEmpty}>
            <p>A quiet field. Add a thought or gather them into a workspace.</p>
          </div>
        ) : null}
      </div>

      <button
        type="button"
        className={styles.fab}
        onClick={() => {
          hapticSelect();
          setSheet("create");
        }}
        aria-label="Add"
      >
        <PlusIcon />
        <span className={styles.fabText}>Add</span>
      </button>

      <ActionSheet
        open={sheet === "create"}
        title="Add"
        actions={[
          { id: "workspace", label: "Workspace", hint: "A space for related thoughts" },
          { id: "note", label: "Note" },
          { id: "checklist", label: "Checklist" },
        ]}
        onClose={() => setSheet(null)}
        onPick={onPickSheet}
      />
      <ActionSheet
        open={sheet === "node" && !!focus}
        title={focus?.title || ""}
        actions={nodeActions}
        onClose={() => setSheet(null)}
        onPick={onPickSheet}
      />
      <ActionSheet
        open={sheet === "move" && !!focus}
        title="Move to"
        actions={moveActions}
        onClose={() => setSheet(null)}
        onPick={onPickSheet}
      />
      <ActionSheet
        open={sheet === "delete" && !!focus}
        title={
          focus?.kind === "workspace" ? "Delete this workspace?" : "Delete?"
        }
        message={
          focus?.kind === "workspace"
            ? "Notes, lists, and folders inside move up one level."
            : "This cannot be undone."
        }
        actions={[{ id: "confirm", label: "Delete", danger: true }]}
        onClose={() => setSheet(null)}
        onPick={onPickSheet}
      />
      <ActionSheet
        open={sheet === "export" && focus?.kind === "workspace"}
        title={`Export ${focus?.title || "workspace"}?`}
        message="Notes become .md files in nested folders, written exactly as they are. Checklists aren’t included."
        actions={[{ id: "confirm", label: "Export Markdown folder" }]}
        onClose={() => setSheet(null)}
        onPick={onPickSheet}
      />

      {nameKind ? (
        <form
          className={styles.graphPrompt}
          onSubmit={(e) => {
            e.preventDefault();
            const title = name.trim() || "Workspace";
            const kind = nameKind;
            setNameKind(null);
            if (kind === "create") onCreateWorkspace(title);
            else if (focus?.kind === "workspace") {
              onRenameWorkspace(focus.id, title);
            }
          }}
        >
          <label>
            Workspace name
            <input
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Home"
            />
          </label>
          <div className={styles.graphPromptRow}>
            <button
              type="button"
              className={styles.ghostBtn}
              onClick={() => setNameKind(null)}
            >
              Cancel
            </button>
            <button type="submit" className={styles.primaryBtn}>
              {nameKind === "create" ? "Create" : "Save"}
            </button>
          </div>
        </form>
      ) : null}
    </div>
  );
}
