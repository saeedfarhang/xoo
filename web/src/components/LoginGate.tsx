"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  authDev,
  authLogin,
  authTelegramInitData,
  authTelegramLink,
  authTelegramWidget,
  clearSessionToken,
  getSessionToken,
  type Me,
  type TelegramWidgetPayload,
  reportAuthProbe,
} from "@/lib/api";
import { BrandMark } from "@/components/BrandMark";
import { getWebApp } from "@/lib/telegram";
import styles from "./LoginGate.module.css";

const BOT_USERNAME = process.env.NEXT_PUBLIC_BOT_USERNAME || "";
const DEV_MODE = process.env.NEXT_PUBLIC_DEV_MODE === "true";

declare global {
  interface Window {
    onTelegramAuth?: (user: TelegramWidgetPayload) => void;
  }
}

type Props = {
  onAuthed: (me?: Me) => void;
};

async function waitForInitData(timeoutMs = 1500): Promise<string> {
  const started = Date.now();
  while (Date.now() - started < timeoutMs) {
    const data = getWebApp()?.initData || "";
    if (data) return data;
    await new Promise((r) => window.setTimeout(r, 50));
  }
  return getWebApp()?.initData || "";
}

function peekLinkToken(): string {
  if (typeof window === "undefined") return "";
  const fromQuery = new URLSearchParams(window.location.search).get("tg_auth");
  if (fromQuery) return fromQuery;
  const hash = window.location.hash.startsWith("#")
    ? window.location.hash.slice(1)
    : window.location.hash;
  if (hash.includes("=")) {
    const fromHash = new URLSearchParams(hash).get("tg_auth");
    if (fromHash) return fromHash;
  }
  return "";
}

function clearLinkToken() {
  if (typeof window === "undefined") return;
  const url = new URL(window.location.href);
  if (!url.searchParams.has("tg_auth")) return;
  url.searchParams.delete("tg_auth");
  const next = `${url.pathname}${url.search}${url.hash}`;
  window.history.replaceState({}, "", next);
}

function collectAuthProbe(): Record<string, unknown> {
  if (typeof window === "undefined") return {};
  const href = window.location.href;
  const url = new URL(href);
  const searchKeys = Array.from(url.searchParams.keys());
  const search: Record<string, string> = {};
  url.searchParams.forEach((v, k) => {
    search[k] = k === "tg_auth" ? `${v.slice(0, 8)}…(len=${v.length})` : v;
  });
  const hash = window.location.hash || "";
  let hashKeys: string[] = [];
  const hashParams: Record<string, string> = {};
  if (hash.includes("=")) {
    const hp = new URLSearchParams(hash.replace(/^#/, ""));
    hashKeys = Array.from(hp.keys());
    hp.forEach((v, k) => {
      hashParams[k] = k === "tg_auth" ? `${v.slice(0, 8)}…(len=${v.length})` : v;
    });
  }
  const wa = getWebApp();
  const initData = wa?.initData || "";
  const initKeys = initData
    ? Array.from(new URLSearchParams(initData).keys())
    : [];
  const unsafe = wa?.initDataUnsafe;
  const tgAuth = peekLinkToken();
  return {
    href: href.replace(/tg_auth=[^&#]*/g, "tg_auth=REDACTED"),
    origin: window.location.origin,
    pathname: window.location.pathname,
    search_keys: searchKeys,
    search,
    hash_len: hash.length,
    hash_keys: hashKeys,
    hash_params: hashParams,
    has_tg_auth: Boolean(tgAuth),
    tg_auth_len: tgAuth.length,
    has_webapp: Boolean(wa),
    webapp_platform: wa?.platform || "",
    webapp_version: wa?.version || "",
    init_data_len: initData.length,
    init_data_keys: initKeys,
    start_param: unsafe?.start_param || "",
    unsafe_auth_date: unsafe?.auth_date || 0,
    unsafe_user_id: unsafe?.user?.id || 0,
    api_url: process.env.NEXT_PUBLIC_API_URL || "",
    telegram_api_url: process.env.NEXT_PUBLIC_TELEGRAM_API_URL || "",
  };
}

export function LoginGate({ onAuthed }: Props) {
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const widgetHost = useRef<HTMLDivElement>(null);

  const finish = useCallback(
    (me?: Me) => {
      setBusy(false);
      onAuthed(me);
    },
    [onAuthed],
  );

  useEffect(() => {
    let cancelled = false;
    (async () => {
      setError(null);
      try {
        const probe = collectAuthProbe();
        void reportAuthProbe({ stage: "login-start", ...probe });
        const linkToken = peekLinkToken();
        if (linkToken) {
          const res = await authTelegramLink(linkToken, probe);
          clearLinkToken();
          if (!cancelled) finish(res.user);
          return;
        }
        if (getSessionToken()) {
          if (!cancelled) finish();
          return;
        }
        if (DEV_MODE) {
          const res = await authDev();
          if (!cancelled) finish(res.user);
          return;
        }
        const initData = await waitForInitData();
        if (initData) {
          const res = await authTelegramInitData(initData, {
            ...probe,
            init_data_len: initData.length,
          });
          if (!cancelled) finish(res.user);
          return;
        }
        void reportAuthProbe({ stage: "login-no-credentials", ...probe });
      } catch (e) {
        clearSessionToken();
        if (!cancelled) {
          setError(e instanceof Error ? e.message : "Sign-in failed");
        }
      } finally {
        if (!cancelled) setBusy(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [finish]);

  useEffect(() => {
    if (busy || !BOT_USERNAME || !widgetHost.current) return;
    window.onTelegramAuth = async (user) => {
      setError(null);
      setBusy(true);
      try {
        const res = await authTelegramWidget(user);
        finish(res.user);
      } catch (e) {
        setError(e instanceof Error ? e.message : "Telegram sign-in failed");
        setBusy(false);
      }
    };
    const script = document.createElement("script");
    script.src = "https://telegram.org/js/telegram-widget.js?22";
    script.async = true;
    script.setAttribute("data-telegram-login", BOT_USERNAME);
    script.setAttribute("data-size", "large");
    script.setAttribute("data-radius", "8");
    script.setAttribute("data-onauth", "onTelegramAuth(user)");
    script.setAttribute("data-request-access", "write");
    widgetHost.current.innerHTML = "";
    widgetHost.current.appendChild(script);
    return () => {
      delete window.onTelegramAuth;
    };
  }, [busy, finish]);

  const onPasswordLogin = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const res = await authLogin(username, password);
      finish(res.user);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Login failed");
      setBusy(false);
    }
  };

  return (
    <div className={styles.gate}>
      <div className={styles.card}>
        <div className={styles.brand}>
          <BrandMark size={56} className={styles.mark} alt="Biblique" />
          <h1 className={styles.title}>Biblique</h1>
          <p className={styles.sub}>
            Sign in with Telegram once. Optionally add a username and password
            for backup access.
          </p>
        </div>

        {error ? (
          <p className={styles.error} role="alert">
            {error}
          </p>
        ) : null}

        {busy ? <p className={styles.hint}>Signing in…</p> : null}

        {!busy ? (
          <>
            {DEV_MODE ? (
              <button
                type="button"
                className={styles.primary}
                onClick={async () => {
                  setError(null);
                  setBusy(true);
                  try {
                    const res = await authDev();
                    finish(res.user);
                  } catch (e) {
                    setError(
                      e instanceof Error ? e.message : "Dev sign-in failed",
                    );
                    setBusy(false);
                  }
                }}
              >
                Continue as Dev
              </button>
            ) : null}

            {BOT_USERNAME ? (
              <div className={styles.widget} ref={widgetHost} />
            ) : (
              <p className={styles.hint}>Open this app from Telegram</p>
            )}

            <div className={styles.divider}>
              <span>or username</span>
            </div>

            <form className={styles.form} onSubmit={onPasswordLogin}>
              <label className={styles.label}>
                Username
                <input
                  className={styles.input}
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  required
                  minLength={3}
                />
              </label>
              <label className={styles.label}>
                Password
                <input
                  className={styles.input}
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                  minLength={8}
                />
              </label>
              <button type="submit" className={styles.primary}>
                Sign in
              </button>
            </form>
          </>
        ) : null}
      </div>
    </div>
  );
}
