"use client";

import { useEffect, useState, type ReactNode } from "react";
import { getWebApp } from "@/lib/telegram";

type Props = {
  children: ReactNode;
};

/** Same-origin copy (avoids CDN HTML error pages → SyntaxError). */
const LOCAL_SCRIPT = "/telegram-web-app.js";
/** Official CDN fallback when local file is missing. */
const CDN_SCRIPT = "https://telegram.org/js/telegram-web-app.js";

export function TelegramProvider({ children }: Props) {
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let cancelled = false;
    let timer = 0;

    const boot = () => {
      if (cancelled) return;
      const wa = getWebApp();
      if (wa) {
        try {
          wa.ready();
          wa.expand();
        } catch {
          /* older clients */
        }
      }
      setReady(true);
    };

    if (getWebApp()) {
      boot();
      return;
    }

    const loadScript = (src: string, next?: () => void) => {
      const existing = document.querySelector(
        `script[data-telegram-web-app="${src}"]`,
      ) as HTMLScriptElement | null;
      if (existing) {
        if (getWebApp()) {
          boot();
          return;
        }
        existing.addEventListener("load", boot);
        existing.addEventListener("error", () => next?.() ?? boot());
        timer = window.setTimeout(boot, 400);
        return;
      }

      const script = document.createElement("script");
      script.src = src;
      script.async = true;
      script.dataset.telegramWebApp = src;
      script.addEventListener("load", () => {
        if (getWebApp() || !next) boot();
        else next();
      });
      script.addEventListener("error", () => {
        script.remove();
        if (next) next();
        else boot();
      });
      document.head.appendChild(script);
      timer = window.setTimeout(() => {
        if (!cancelled && !getWebApp()) {
          if (next) next();
          else boot();
        }
      }, 1200);
    };

    loadScript(LOCAL_SCRIPT, () => loadScript(CDN_SCRIPT));

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, []);

  if (!ready) {
    return <div className="xoo-boot" aria-busy="true" aria-label="Loading" />;
  }

  return <>{children}</>;
}
