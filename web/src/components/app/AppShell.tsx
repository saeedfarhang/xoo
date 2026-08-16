"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import {
  client,
  getSessionToken,
  type Checklist,
  type Me,
  type Note,
} from "@/lib/api";
import { AccountSettings } from "@/components/AccountSettings";
import { BrandMark } from "@/components/BrandMark";
import { LoginGate } from "@/components/LoginGate";
import {
  applyTelegramChrome,
  hapticImpact,
  hapticSelect,
} from "@/lib/telegram";
import { useTheme } from "@/lib/theme";
import { ChecklistEditor } from "./ChecklistEditor";
import { ChecklistsList } from "./ChecklistsList";
import { useTelegramBack } from "./hooks";
import { BackIcon, MoonIcon, SunIcon } from "./icons";
import { ListSkeleton } from "./ListSkeleton";
import { NoteEditor } from "./NoteEditor";
import { NotesList } from "./NotesList";
import type { Tab, View } from "./types";
import styles from "../AppShell.module.css";

export function AppShell() {
  const { theme, toggle } = useTheme();
  const [authed, setAuthed] = useState(false);
  const [authChecked, setAuthChecked] = useState(false);
  const [me, setMe] = useState<Me | null>(null);
  const [showAccount, setShowAccount] = useState(false);
  const [tab, setTab] = useState<Tab>("notes");
  const [view, setView] = useState<View>({ kind: "list" });
  const [notes, setNotes] = useState<Note[]>([]);
  const [checklists, setChecklists] = useState<Checklist[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [userLabel, setUserLabel] = useState("");

  const refresh = useCallback(async () => {
    setError(null);
    try {
      const [profile, n, c] = await Promise.all([
        client.me(),
        client.listNotes(),
        client.listChecklists(),
      ]);
      setMe(profile);
      setUserLabel(
        profile.first_name || profile.username || `User ${profile.id}`,
      );
      setNotes(n);
      setChecklists(c);
      setAuthed(true);
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Failed to load";
      if (
        msg.includes("missing auth") ||
        msg.includes("invalid session") ||
        msg.includes("invalid telegram") ||
        msg.includes("telegram login expired") ||
        msg.includes("Unauthorized")
      ) {
        setAuthed(false);
        setMe(null);
      }
      setError(msg);
    } finally {
      setLoading(false);
      setAuthChecked(true);
    }
  }, []);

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
      void refresh();
    } else {
      setLoading(false);
      setAuthChecked(true);
    }
  }, [refresh]);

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
      void refresh();
    },
    [refresh],
  );

  const onSignedOut = useCallback(() => {
    setAuthed(false);
    setMe(null);
    setShowAccount(false);
    setNotes([]);
    setChecklists([]);
    setUserLabel("");
    setError(null);
  }, []);

  const goList = useCallback(() => {
    setView({ kind: "list" });
  }, []);

  const leaveEditor = useCallback(async () => {
    await refresh();
    setView({ kind: "list" });
  }, [refresh]);

  const editorBackRef = useRef<(() => void) | null>(null);

  const requestEditorBack = useCallback(() => {
    if (editorBackRef.current) {
      editorBackRef.current();
      return;
    }
    void leaveEditor();
  }, [leaveEditor]);

  useTelegramBack(view.kind !== "list", requestEditorBack);

  const openTab = (t: Tab) => {
    if (t === tab && view.kind === "list") return;
    hapticSelect();
    setTab(t);
    setView({ kind: "list" });
  };

  const inEditor = view.kind !== "list";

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

  return (
    <div className={styles.shell} data-view={view.kind}>
      {view.kind !== "note" ? (
        <header className={styles.header}>
          {inEditor ? (
            <button
              type="button"
              className={styles.backBtn}
              onClick={requestEditorBack}
              aria-label="Back to list"
            >
              <BackIcon />
              <span>Back</span>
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
                {userLabel ? (
                  <span className={styles.brandSub}>{userLabel}</span>
                ) : null}
              </div>
            </button>
          )}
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
        </header>
      ) : null}

      {!inEditor ? (
        <div className={styles.tabs} role="tablist" aria-label="Sections">
          <div className={styles.tabThumb} data-active={tab} aria-hidden />
          <button
            type="button"
            role="tab"
            aria-selected={tab === "notes"}
            className={`${styles.tab} ${tab === "notes" ? styles.tabActive : ""}`}
            onClick={() => openTab("notes")}
          >
            Notes
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === "checklists"}
            className={`${styles.tab} ${tab === "checklists" ? styles.tabActive : ""}`}
            onClick={() => openTab("checklists")}
          >
            Checklists
          </button>
        </div>
      ) : null}

      <main className={styles.main}>
        {error && !inEditor ? (
          <div className={styles.errorBanner} role="alert">
            <p>{error}</p>
            <button
              type="button"
              className={styles.ghostBtn}
              onClick={() => {
                setLoading(true);
                void refresh();
              }}
            >
              Retry
            </button>
          </div>
        ) : null}

        {loading ? <ListSkeleton /> : null}

        {!loading && view.kind === "list" && tab === "notes" ? (
          <NotesList
            notes={notes}
            onCreate={() => {
              hapticImpact("light");
              setView({ kind: "note", id: "new" });
            }}
            onOpen={(id) => {
              hapticImpact("light");
              setView({ kind: "note", id });
            }}
          />
        ) : null}

        {!loading && view.kind === "list" && tab === "checklists" ? (
          <ChecklistsList
            checklists={checklists}
            onCreate={() => {
              hapticImpact("light");
              setView({ kind: "checklist", id: "new" });
            }}
            onOpen={(id) => {
              hapticImpact("light");
              setView({ kind: "checklist", id });
            }}
            onRefresh={refresh}
          />
        ) : null}

        {!loading && view.kind === "note" ? (
          <NoteEditor
            id={view.id}
            onCreated={(note) => {
              setNotes((prev) => [note, ...prev.filter((n) => n.id !== note.id)]);
              setView({ kind: "note", id: note.id });
            }}
            onSynced={(note) => {
              setNotes((prev) => [note, ...prev.filter((n) => n.id !== note.id)]);
            }}
            onBack={(note) => {
              if (note) {
                setNotes((prev) => [
                  note,
                  ...prev.filter((n) => n.id !== note.id),
                ]);
              }
              setView({ kind: "list" });
            }}
            onDeleted={(noteId) => {
              setNotes((prev) => prev.filter((n) => n.id !== noteId));
              setView({ kind: "list" });
            }}
            onCancel={goList}
            registerBack={(fn) => {
              editorBackRef.current = fn;
            }}
          />
        ) : null}

        {!loading && view.kind === "checklist" ? (
          <ChecklistEditor
            id={view.id}
            onBack={leaveEditor}
            onCancel={goList}
            onOpen={(id) => setView({ kind: "checklist", id })}
            registerBack={(fn) => {
              editorBackRef.current = fn;
            }}
          />
        ) : null}
      </main>
    </div>
  );
}
