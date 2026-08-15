type HapticImpact = "light" | "medium" | "heavy" | "rigid" | "soft";
type HapticNotification = "error" | "success" | "warning";

type TelegramWebApp = {
  initData: string;
  initDataUnsafe?: {
    query_id?: string;
    user?: { id?: number; username?: string; first_name?: string };
    auth_date?: number;
    hash?: string;
    start_param?: string;
    chat_type?: string;
    chat_instance?: string;
  };
  version?: string;
  platform?: string;
  colorScheme?: "light" | "dark";
  ready: () => void;
  expand: () => void;
  setHeaderColor?: (color: string) => void;
  setBackgroundColor?: (color: string) => void;
  BackButton?: {
    show: () => void;
    hide: () => void;
    onClick: (cb: () => void) => void;
    offClick: (cb: () => void) => void;
    isVisible?: boolean;
  };
  HapticFeedback?: {
    impactOccurred: (style: HapticImpact) => void;
    notificationOccurred: (type: HapticNotification) => void;
    selectionChanged: () => void;
  };
};

export function getWebApp(): TelegramWebApp | undefined {
  if (typeof window === "undefined") return undefined;
  return (window as Window & { Telegram?: { WebApp?: TelegramWebApp } })
    .Telegram?.WebApp;
}

export function hapticImpact(style: HapticImpact = "light") {
  try {
    getWebApp()?.HapticFeedback?.impactOccurred(style);
  } catch {
    /* ignore */
  }
}

export function hapticNotify(type: HapticNotification) {
  try {
    getWebApp()?.HapticFeedback?.notificationOccurred(type);
  } catch {
    /* ignore */
  }
}

export function hapticSelect() {
  try {
    getWebApp()?.HapticFeedback?.selectionChanged();
  } catch {
    /* ignore */
  }
}

export function applyTelegramChrome(theme: "light" | "dark") {
  const wa = getWebApp();
  if (!wa) return;
  const bg = theme === "dark" ? "#0a0a0a" : "#ffffff";
  const header = theme === "dark" ? "#121212" : "#fdfdfd";
  try {
    wa.setHeaderColor?.(header);
    wa.setBackgroundColor?.(bg);
  } catch {
    /* older clients */
  }
}
