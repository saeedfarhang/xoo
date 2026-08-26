"use client";

import { useState, type FormEvent } from "react";
import { authLogout, client, userMessage, type Me } from "@/lib/api";
import styles from "./AccountSettings.module.css";

type Props = {
  me: Me;
  onClose: () => void;
  onUpdated: (me: Me) => void;
  onSignedOut: () => void;
};

export function AccountSettings({ me, onClose, onUpdated, onSignedOut }: Props) {
  const [username, setUsername] = useState(me.login_username || "");
  const [password, setPassword] = useState("");
  const [currentPassword, setCurrentPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [ok, setOk] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [resetCode, setResetCode] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [newPassword2, setNewPassword2] = useState("");

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setOk(null);
    setBusy(true);
    try {
      const updated = await client.setCredentials({
        username,
        password,
        current_password: me.has_password ? currentPassword : undefined,
      });
      setPassword("");
      setCurrentPassword("");
      setOk("Backup login saved.");
      onUpdated(updated);
    } catch (err) {
      setError(userMessage(err, "credentials"));
    } finally {
      setBusy(false);
    }
  };

  const startReset = async () => {
    setError(null);
    setOk(null);
    setBusy(true);
    try {
      await client.requestPasswordReset();
      setResetCode("");
      setNewPassword("");
      setNewPassword2("");
      setResetting(true);
      setOk("We sent a code to Telegram. It expires in 10 minutes.");
    } catch (err) {
      setError(userMessage(err, "reset"));
    } finally {
      setBusy(false);
    }
  };

  const onResetConfirm = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setOk(null);
    if (newPassword !== newPassword2) {
      setError("Those passwords don’t match.");
      return;
    }
    setBusy(true);
    try {
      const updated = await client.confirmPasswordReset(resetCode, newPassword);
      setResetting(false);
      setCurrentPassword("");
      setPassword("");
      setOk("Backup password updated.");
      onUpdated(updated);
    } catch (err) {
      setError(userMessage(err, "reset"));
    } finally {
      setBusy(false);
    }
  };

  const signOut = async () => {
    await authLogout();
    onSignedOut();
  };

  return (
    <div className={styles.panel} role="dialog" aria-label="Account">
      <div className={styles.head}>
        <h2 className={styles.title}>Account</h2>
        <button type="button" className={styles.close} onClick={onClose}>
          Close
        </button>
      </div>

      <p className={styles.meta}>
        Signed in as {me.first_name || me.username || `User ${me.id}`}
        {me.has_password && me.login_username
          ? ` · backup @${me.login_username}`
          : ""}
      </p>

      {resetting ? (
        <form className={styles.form} onSubmit={onResetConfirm}>
          <h3 className={styles.section}>Reset backup password</h3>
          <p className={styles.help}>
            Enter the 6-digit code from Telegram, then choose a new password.
            Open the Biblique bot if you don’t see it.
          </p>
          <label className={styles.label}>
            Code
            <input
              className={styles.input}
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
          {error ? (
            <p className={styles.error} role="alert">
              {error}
            </p>
          ) : null}
          {ok ? <p className={styles.ok}>{ok}</p> : null}
          <button type="submit" className={styles.primary} disabled={busy}>
            {busy ? "Saving…" : "Set new password"}
          </button>
          <button
            type="button"
            className={styles.textBtn}
            onClick={() => void startReset()}
            disabled={busy}
          >
            Resend code
          </button>
          <button
            type="button"
            className={styles.textBtn}
            onClick={() => {
              setResetting(false);
              setError(null);
              setOk(null);
            }}
            disabled={busy}
          >
            Cancel
          </button>
        </form>
      ) : (
        <form className={styles.form} onSubmit={onSubmit}>
          <h3 className={styles.section}>Backup login</h3>
          <p className={styles.help}>
            Set a username and password so you can open Biblique in a browser if
            Telegram is unavailable. If you forget the password, we can send a
            reset code to this Telegram account.
          </p>
          <label className={styles.label}>
            Username
            <input
              className={styles.input}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoComplete="username"
              required
              minLength={3}
              maxLength={32}
              pattern="[A-Za-z0-9_]+"
            />
          </label>
          {me.has_password ? (
            <label className={styles.label}>
              Current password
              <input
                className={styles.input}
                type="password"
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                autoComplete="current-password"
                required
              />
            </label>
          ) : null}
          <label className={styles.label}>
            {me.has_password ? "New password" : "Password"}
            <input
              className={styles.input}
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="new-password"
              required
              minLength={8}
            />
          </label>
          {error ? (
            <p className={styles.error} role="alert">
              {error}
            </p>
          ) : null}
          {ok ? <p className={styles.ok}>{ok}</p> : null}
          <button type="submit" className={styles.primary} disabled={busy}>
            {busy ? "Saving…" : "Save backup login"}
          </button>
          {me.has_password ? (
            <button
              type="button"
              className={styles.textBtn}
              onClick={() => void startReset()}
              disabled={busy}
            >
              Forgot current password?
            </button>
          ) : null}
        </form>
      )}

      <button type="button" className={styles.signOut} onClick={() => void signOut()}>
        Sign out
      </button>
    </div>
  );
}
