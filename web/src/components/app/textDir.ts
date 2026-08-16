export type DirMode = "auto" | "ltr" | "rtl";
export type TextDir = "ltr" | "rtl";

const RTL_CHAR =
  /[\u0590-\u08FF\uFB1D-\uFDFF\uFE70-\uFEFC]/;
const LTR_CHAR = /[A-Za-z\u00C0-\u024F\u0370-\u03FF\u0400-\u04FF]/;

export function detectTextDir(text: string): TextDir {
  for (const ch of text) {
    if (RTL_CHAR.test(ch)) return "rtl";
    if (LTR_CHAR.test(ch)) return "ltr";
  }
  return "ltr";
}

export function resolveTextDir(mode: DirMode, text: string): TextDir {
  if (mode !== "auto") return mode;
  return detectTextDir(text);
}

export function nextDirMode(mode: DirMode): DirMode {
  if (mode === "auto") return "rtl";
  if (mode === "rtl") return "ltr";
  return "auto";
}
