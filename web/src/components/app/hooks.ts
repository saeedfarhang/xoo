import { useEffect } from "react";
import { getWebApp } from "@/lib/telegram";

export function useKeyboardInset() {
  useEffect(() => {
    const root = document.documentElement;
    const apply = () => {
      const vv = window.visualViewport;
      if (!vv) {
        root.style.setProperty("--kb", "0px");
        return;
      }
      const inset = Math.max(0, window.innerHeight - vv.height - vv.offsetTop);
      root.style.setProperty("--kb", `${Math.round(inset)}px`);
    };
    apply();
    window.visualViewport?.addEventListener("resize", apply);
    window.visualViewport?.addEventListener("scroll", apply);
    window.addEventListener("resize", apply);
    return () => {
      window.visualViewport?.removeEventListener("resize", apply);
      window.visualViewport?.removeEventListener("scroll", apply);
      window.removeEventListener("resize", apply);
      root.style.setProperty("--kb", "0px");
    };
  }, []);
}

export function useTelegramBack(active: boolean, onBack: () => void) {
  useEffect(() => {
    const back = getWebApp()?.BackButton;
    if (!back) return;
    if (!active) {
      back.hide();
      return;
    }
    const handler = () => onBack();
    back.show();
    back.onClick(handler);
    return () => {
      back.offClick(handler);
      back.hide();
    };
  }, [active, onBack]);
}
