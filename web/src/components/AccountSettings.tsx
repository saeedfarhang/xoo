"use client";

import { useState, type FormEvent } from "react";
import { authLogout, client, type Me } from "@/lib/api";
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
      setError(err instanceof Error ? err.message : "Failed to save");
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

      <form className={styles.form} onSubmit={onSubmit}>
        <h3 className={styles.section}>Backup login</h3>
        <p className={styles.help}>
          Set a username and password so you can open Biblique in a browser if
          Telegram is unavailable. You still need Telegram once to create the
          account.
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
      </form>

      <button type="button" className={styles.signOut} onClick={() => void signOut()}>
        Sign out
      </button>
    </div>
  );
}
