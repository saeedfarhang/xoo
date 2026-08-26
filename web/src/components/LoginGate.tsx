"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  authConfirmPasswordReset,
  authDev,
  authLogin,
  authRequestPasswordReset,
  authTelegramInitData,
  authTelegramLink,
  authTelegramWidget,
  clearSessionToken,
  getSessionToken,
  userMessage,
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
  const [screen, setScreen] = useState<"login" | "reset-ask" | "reset-code">(
    "login",
  );
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [resetCode, setResetCode] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [newPassword2, setNewPassword2] = useState("");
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
          setError(userMessage(e, "telegram"));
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
    if (busy || screen !== "login" || !BOT_USERNAME || !widgetHost.current) return;
    window.onTelegramAuth = async (user) => {
      setError(null);
      setBusy(true);
      try {
        const res = await authTelegramWidget(user);
        finish(res.user);
      } catch (e) {
        setError(userMessage(e, "telegram"));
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
  }, [busy, finish, screen]);

  const onPasswordLogin = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const res = await authLogin(username, password);
      finish(res.user);
    } catch (err) {
      setError(userMessage(err, "signIn"));
      setBusy(false);
    }
  };

  const sendResetCode = async () => {
    setError(null);
    setBusy(true);
    try {
      await authRequestPasswordReset(username);
      setScreen("reset-code");
    } catch (err) {
      setError(userMessage(err, "reset"));
    } finally {
      setBusy(false);
    }
  };

  const onResetRequest = async (e: FormEvent) => {
    e.preventDefault();
    await sendResetCode();
  };

  const onResetConfirm = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    if (newPassword !== newPassword2) {
      setError("Those passwords don’t match.");
      return;
    }
    setBusy(true);
    try {
      const res = await authConfirmPasswordReset(
        username,
        resetCode,
        newPassword,
      );
      finish(res.user);
    } catch (err) {
      setError(userMessage(err, "reset"));
      setBusy(false);
    }
  };

  const goLogin = () => {
    setError(null);
    setScreen("login");
  };

  const subtitle =
    screen === "reset-ask"
      ? "Enter your backup username. We’ll send a code to the Telegram account that created it."
      : screen === "reset-code"
        ? "If that username has a backup login, we sent a 6-digit code to Telegram. It expires in 10 minutes."
        : "Sign in with Telegram once. Optionally add a username and password for backup access.";

  return (
    <div className={styles.gate}>
      <div className={styles.card}>
        <div className={styles.brand}>
          <BrandMark size={56} className={styles.mark} alt="Biblique" />
          <h1 className={styles.title}>Biblique</h1>
          <p className={styles.sub}>{subtitle}</p>
        </div>

        {error ? (
          <p className={styles.error} role="alert">
            {error}
          </p>
        ) : null}

        {busy && screen === "login" ? (
          <p className={styles.hint}>Signing in…</p>
        ) : null}

        {screen === "login" && !busy ? (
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
                    setError(userMessage(e, "signIn"));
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
            <button
              type="button"
              className={styles.textBtn}
              onClick={() => {
                setError(null);
                setScreen("reset-ask");
              }}
            >
              Forgot password?
            </button>
          </>
        ) : null}

        {screen === "reset-ask" ? (
          <form className={styles.form} onSubmit={onResetRequest}>
            <label className={styles.label}>
              Username
              <input
                className={styles.input}
                autoComplete="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
                minLength={3}
                autoFocus
              />
            </label>
            <button type="submit" className={styles.primary} disabled={busy}>
              {busy ? "Sending…" : "Send Telegram code"}
            </button>
            <button
              type="button"
              className={styles.textBtn}
              onClick={goLogin}
              disabled={busy}
            >
              Back to sign in
            </button>
          </form>
        ) : null}

        {screen === "reset-code" ? (
          <form className={styles.form} onSubmit={onResetConfirm}>
            <p className={styles.hint}>
              Open the Biblique bot if you don’t see a message.
            </p>
            <label className={styles.label}>
              Code
              <input
                className={`${styles.input} ${styles.codeInput}`}
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="[0-9]*"
                maxLength={8}
                value={resetCode}
                onChange={(e) => setResetCode(e.target.value)}
                required
                autoFocus
              />
            </label>
            <label className={styles.label}>
              New password
              <input
                className={styles.input}
                type="password"
                autoComplete="new-password"
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                required
                minLength={8}
              />
            </label>
            <label className={styles.label}>
              Confirm password
              <input
                className={styles.input}
                type="password"
                autoComplete="new-password"
                value={newPassword2}
                onChange={(e) => setNewPassword2(e.target.value)}
                required
                minLength={8}
              />
            </label>
            <button type="submit" className={styles.primary} disabled={busy}>
              {busy ? "Saving…" : "Set new password"}
            </button>
            <button
              type="button"
              className={styles.textBtn}
              onClick={() => void sendResetCode()}
              disabled={busy}
            >
              Resend code
            </button>
            <button
              type="button"
              className={styles.textBtn}
              onClick={goLogin}
              disabled={busy}
            >
              Back to sign in
            </button>
          </form>
        ) : null}
      </div>
    </div>
  );
}
