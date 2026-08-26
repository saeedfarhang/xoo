"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import {
  client,
  getSessionToken,
  isAuthError,
  userMessage,
  type ErrorAction,
  type GraphPayload,
  type Me,
  type Workspace,
} from "@/lib/api";
import { ExportCancelled } from "@/lib/saveFile";
import { AccountSettings } from "@/components/AccountSettings";
import { ActionSheet } from "@/components/ActionSheet";
import { BrandMark } from "@/components/BrandMark";
import { LoginGate } from "@/components/LoginGate";
import {
  applyTelegramChrome,
  hapticImpact,
  hapticNotify,
  hapticSelect,
} from "@/lib/telegram";
import { useTheme } from "@/lib/theme";
import { ChecklistEditor } from "./ChecklistEditor";
import { useTelegramBack } from "./hooks";
import { BackIcon, ExportIcon, MoonIcon, SunIcon } from "./icons";
import { ListSkeleton } from "./ListSkeleton";
import { NoteEditor } from "./NoteEditor";
import { WorkspaceGraph } from "./WorkspaceGraph";
import type { View } from "./types";
import styles from "../AppShell.module.css";

export function AppShell() {
  const { theme, toggle } = useTheme();
  const [authed, setAuthed] = useState(false);
  const [authChecked, setAuthChecked] = useState(false);
  const [me, setMe] = useState<Me | null>(null);
  const [showAccount, setShowAccount] = useState(false);
  const [view, setView] = useState<View>({ kind: "graph", workspaceId: null });
  const [graph, setGraph] = useState<GraphPayload | null>(null);
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [userLabel, setUserLabel] = useState("");
  const [renameOpen, setRenameOpen] = useState(false);
  const [renameTitle, setRenameTitle] = useState("");
  const [exportOpen, setExportOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [exportToast, setExportToast] = useState<string | null>(null);

  const graphId =
    view.kind === "graph"
      ? view.workspaceId
      : view.kind === "note" || view.kind === "checklist"
        ? view.returnTo
        : null;

  const loadGraph = useCallback(async (workspaceId: string | null) => {
    const [g, all] = await Promise.all([
      client.listGraph(workspaceId),
      client.listWorkspaces(),
    ]);
    setGraph(g);
    setWorkspaces(all);
  }, []);

  const bootstrap = useCallback(async () => {
    setError(null);
    try {
      const profile = await client.me();
      setMe(profile);
      setUserLabel(
        profile.first_name || profile.username || `User ${profile.id}`,
      );
      setAuthed(true);
      await loadGraph(null);
    } catch (e) {
      if (isAuthError(e)) {
        setAuthed(false);
        setMe(null);
      } else {
        setError(userMessage(e, "load"));
        if (getSessionToken() || process.env.NEXT_PUBLIC_DEV_MODE === "true") {
          setAuthed(true);
        }
      }
    } finally {
      setLoading(false);
      setAuthChecked(true);
    }
  }, [loadGraph]);

  useEffect(() => {
    const hasLink =
      typeof window !== "undefined" &&
      new URLSearchParams(window.location.search).has("tg_auth");
    if (hasLink) {
      setAuthed(false);
      setLoading(false);
      setAuthChecked(true);
      return;
    }
    if (getSessionToken() || process.env.NEXT_PUBLIC_DEV_MODE === "true") {
      void bootstrap();
    } else {
      setLoading(false);
      setAuthChecked(true);
    }
  }, [bootstrap]);

  useEffect(() => {
    applyTelegramChrome(theme);
  }, [theme]);

  const onAuthed = useCallback(
    (profile?: Me) => {
      setAuthed(true);
      if (profile) {
        setMe(profile);
        setUserLabel(
          profile.first_name || profile.username || `User ${profile.id}`,
        );
      }
      setLoading(true);
      setView({ kind: "graph", workspaceId: null });
      void bootstrap();
    },
    [bootstrap],
  );

  const onSignedOut = useCallback(() => {
    setAuthed(false);
    setMe(null);
    setShowAccount(false);
    setGraph(null);
    setWorkspaces([]);
    setUserLabel("");
    setError(null);
  }, []);

  const goGraph = useCallback((workspaceId: string | null) => {
    setView({ kind: "graph", workspaceId });
    setLoading(true);
    void loadGraph(workspaceId)
      .catch((e) => {
        if (isAuthError(e)) {
          setAuthed(false);
          setMe(null);
          return;
        }
        setError(userMessage(e, "load"));
      })
      .finally(() => setLoading(false));
  }, [loadGraph]);

  const leaveEditor = useCallback(async () => {
    const back =
      view.kind === "note" || view.kind === "checklist" ? view.returnTo : null;
    setView({ kind: "graph", workspaceId: back });
    setLoading(true);
    try {
      await loadGraph(back);
    } finally {
      setLoading(false);
    }
  }, [loadGraph, view]);

  const editorBackRef = useRef<(() => void) | null>(null);

  const requestEditorBack = useCallback(() => {
    if (editorBackRef.current) {
      editorBackRef.current();
      return;
    }
    void leaveEditor();
  }, [leaveEditor]);

  const graphBack = useCallback(() => {
    if (view.kind !== "graph" || !view.workspaceId) return;
    const parentId = graph?.current?.parent_id ?? null;
    goGraph(parentId);
  }, [goGraph, graph, view]);

  const inEditor = view.kind === "note" || view.kind === "checklist";
  const inNestedGraph = view.kind === "graph" && view.workspaceId !== null;

  useTelegramBack(
    inEditor || inNestedGraph,
    inEditor ? requestEditorBack : graphBack,
  );

  const mutateGraph = async (
    fn: () => Promise<unknown>,
    action: ErrorAction = "save",
  ) => {
    try {
      await fn();
      await loadGraph(graphId);
    } catch (e) {
      if (isAuthError(e)) {
        setAuthed(false);
        setMe(null);
        return;
      }
      setError(userMessage(e, action));
    }
  };

  const runExport = async (fn: () => Promise<unknown>, preparing: string) => {
    if (exporting) return;
    setExporting(true);
    setExportToast(preparing);
    setError(null);
    try {
      await fn();
      hapticNotify("success");
      setExportToast("Export ready");
      window.setTimeout(() => setExportToast((cur) => (cur === "Export ready" ? null : cur)), 1800);
    } catch (e) {
      setExportToast(null);
      if (e instanceof ExportCancelled) return;
      hapticNotify("error");
      if (isAuthError(e)) {
        setAuthed(false);
        setMe(null);
        return;
      }
      setError(userMessage(e, "export"));
    } finally {
      setExporting(false);
    }
  };

  if (!authChecked) {
    return (
      <div className={styles.shell}>
        <main className={styles.main}>
          <p className={styles.empty}>Loading…</p>
        </main>
      </div>
    );
  }

  if (!authed) {
    return <LoginGate onAuthed={onAuthed} />;
  }

  if (showAccount && me) {
    return (
      <div className={styles.shell}>
        <header className={styles.header}>
          <button
            type="button"
            className={styles.backBtn}
            onClick={() => setShowAccount(false)}
            aria-label="Back"
          >
            <BackIcon />
            <span>Back</span>
          </button>
          <button
            type="button"
            className={styles.themeBtn}
            onClick={() => {
              hapticImpact("soft");
              toggle();
            }}
            aria-label={
              theme === "dark" ? "Switch to light mode" : "Switch to dark mode"
            }
          >
            {theme === "dark" ? <SunIcon /> : <MoonIcon />}
          </button>
        </header>
        <AccountSettings
          me={me}
          onClose={() => setShowAccount(false)}
          onUpdated={(m) => {
            setMe(m);
            setUserLabel(m.first_name || m.username || `User ${m.id}`);
          }}
          onSignedOut={onSignedOut}
        />
      </div>
    );
  }

  const headerTitle =
    view.kind === "graph" && graph?.current
      ? graph.current.title
      : userLabel;

  return (
    <div className={styles.shell} data-view={view.kind}>
      {view.kind !== "note" ? (
        <header className={styles.header}>
          {inEditor ? (
            <button
              type="button"
              className={styles.backBtn}
              onClick={requestEditorBack}
              aria-label="Back"
            >
              <BackIcon />
              <span>Back</span>
            </button>
          ) : inNestedGraph ? (
            <button
              type="button"
              className={styles.backBtn}
              onClick={graphBack}
              aria-label="Back"
            >
              <BackIcon />
              <span>{graph?.parent?.title || "Back"}</span>
            </button>
          ) : (
            <button
              type="button"
              className={styles.brand}
              onClick={() => {
                hapticSelect();
                setShowAccount(true);
              }}
              aria-label="Open account settings"
            >
              <BrandMark size={28} className={styles.brandMark} />
              <div className={styles.brandText}>
                <span className={styles.brandName}>Biblique</span>
                {headerTitle ? (
                  <span className={styles.brandSub}>{headerTitle}</span>
                ) : null}
              </div>
            </button>
          )}
          {inNestedGraph ? (
            <button
              type="button"
              className={styles.graphHeadTitle}
              onClick={() => {
                hapticSelect();
                setRenameTitle(graph?.current?.title || "");
                setRenameOpen(true);
              }}
              aria-label={`Rename ${headerTitle || "workspace"}`}
            >
              {headerTitle}
            </button>
          ) : null}
          <div className={styles.headerActions}>
            {inNestedGraph ? (
              <button
                type="button"
                className={styles.themeBtn}
                disabled={exporting}
                onClick={() => {
                  hapticSelect();
                  setExportOpen(true);
                }}
                aria-label="Export workspace as Markdown folder"
                title="Export Markdown folder"
              >
                <ExportIcon />
              </button>
            ) : null}
            <button
              type="button"
              className={styles.themeBtn}
              onClick={() => {
                hapticImpact("soft");
                toggle();
              }}
              aria-label={
                theme === "dark" ? "Switch to light mode" : "Switch to dark mode"
              }
              title={theme === "dark" ? "Light mode" : "Dark mode"}
            >
              {theme === "dark" ? <SunIcon /> : <MoonIcon />}
            </button>
          </div>
        </header>
      ) : null}

      <main className={styles.main}>
        {error && view.kind === "graph" ? (
          <div className={styles.errorBanner} role="alert">
            <p>{error}</p>
            <button
              type="button"
              className={styles.ghostBtn}
              onClick={() => {
                setLoading(true);
                void bootstrap();
              }}
            >
              Retry
            </button>
          </div>
        ) : null}

        {loading && view.kind === "graph" ? <ListSkeleton /> : null}

        {!loading && view.kind === "graph" && graph ? (
          <WorkspaceGraph
            graph={graph}
            allWorkspaces={workspaces}
            onOpenWorkspace={(id) => goGraph(id)}
            onOpenNote={(id) =>
              setView({
                kind: "note",
                id,
                returnTo: view.workspaceId,
              })
            }
            onOpenChecklist={(id) =>
              setView({
                kind: "checklist",
                id,
                returnTo: view.workspaceId,
              })
            }
            onCreateWorkspace={(title) =>
              void mutateGraph(
                () => client.createWorkspace(title, view.workspaceId),
                "create",
              )
            }
            onRenameWorkspace={(id, title) =>
              void mutateGraph(() => client.updateWorkspace(id, { title }))
            }
            onExportWorkspace={(id) => {
              const title =
                workspaces.find((w) => w.id === id)?.title || "workspace";
              void runExport(
                () => client.exportWorkspace(id, title),
                `Exporting ${title}…`,
              );
            }}
            onExportNote={(id) => {
              void runExport(() => client.exportNote(id), "Exporting note…");
            }}
            onCreateNote={() =>
              setView({
                kind: "note",
                id: "new",
                returnTo: view.workspaceId,
              })
            }
            onCreateChecklist={() =>
              setView({
                kind: "checklist",
                id: "new",
                returnTo: view.workspaceId,
              })
            }
            onMoveWorkspace={(id, parentId) =>
              void mutateGraph(
                () => client.updateWorkspace(id, { parent_id: parentId }),
                "move",
              )
            }
            onMoveNote={(id, workspaceId) =>
              void mutateGraph(() => client.moveNote(id, workspaceId), "move")
            }
            onMoveChecklist={(id, workspaceId) =>
              void mutateGraph(
                () => client.moveChecklist(id, workspaceId),
                "move",
              )
            }
            onDeleteWorkspace={(id) =>
              void mutateGraph(() => client.deleteWorkspace(id), "delete")
            }
            onDeleteNote={(id) =>
              void mutateGraph(() => client.deleteNote(id), "delete")
            }
            onDeleteChecklist={(id) =>
              void mutateGraph(() => client.deleteChecklist(id), "delete")
            }
          />
        ) : null}

        {renameOpen && graph?.current ? (
          <form
            className={styles.graphPrompt}
            onSubmit={(e) => {
              e.preventDefault();
              const id = graph.current?.id;
              const title = renameTitle.trim() || "Workspace";
              setRenameOpen(false);
              if (!id) return;
              void mutateGraph(() => client.updateWorkspace(id, { title }));
            }}
          >
            <label>
              Workspace name
              <input
                autoFocus
                value={renameTitle}
                onChange={(e) => setRenameTitle(e.target.value)}
                placeholder="e.g. Home"
              />
            </label>
            <div className={styles.graphPromptRow}>
              <button
                type="button"
                className={styles.ghostBtn}
                onClick={() => setRenameOpen(false)}
              >
                Cancel
              </button>
              <button type="submit" className={styles.primaryBtn}>
                Save
              </button>
            </div>
          </form>
        ) : null}

        {view.kind === "note" ? (
          <NoteEditor
            id={view.id}
            workspaceId={view.returnTo}
            onCreated={() => {}}
            onSynced={() => {}}
            onBack={() => void leaveEditor()}
            onDeleted={() => void leaveEditor()}
            onCancel={() => void leaveEditor()}
            registerBack={(fn) => {
              editorBackRef.current = fn;
            }}
          />
        ) : null}

        {view.kind === "checklist" ? (
          <ChecklistEditor
            id={view.id}
            workspaceId={view.returnTo}
            onBack={leaveEditor}
            onCancel={() => void leaveEditor()}
            onOpen={(id) =>
              setView({
                kind: "checklist",
                id,
                returnTo: view.returnTo,
              })
            }
            registerBack={(fn) => {
              editorBackRef.current = fn;
            }}
          />
        ) : null}
      </main>
      <ActionSheet
        open={exportOpen && !!graph?.current}
        title={`Export ${graph?.current?.title || "workspace"}?`}
        message="Notes become .md files in nested folders, written exactly as they are. Checklists aren’t included."
        actions={[{ id: "confirm", label: "Export Markdown folder" }]}
        onClose={() => setExportOpen(false)}
        onPick={(id) => {
          setExportOpen(false);
          const current = graph?.current;
          if (id !== "confirm" || !current) return;
          void runExport(
            () => client.exportWorkspace(current.id, current.title),
            `Exporting ${current.title}…`,
          );
        }}
      />
      {exportToast ? (
        <p className={styles.exportToast} role="status">
          {exportToast}
        </p>
      ) : null}
    </div>
  );
}
