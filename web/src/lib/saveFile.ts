import { filenameFromDisposition, noteFileName } from "./exportName";

export class ExportCancelled extends Error {
  constructor() {
    super("Export cancelled");
    this.name = "ExportCancelled";
  }
}

function isAbort(e: unknown): boolean {
  return (
    (e instanceof DOMException && e.name === "AbortError") ||
    (e instanceof Error && e.name === "AbortError")
  );
}

export async function saveFile(
  blob: Blob,
  filename: string,
): Promise<"shared" | "downloaded"> {
  const type = blob.type || "application/octet-stream";
  const file = new File([blob], filename, { type });
  const coarse =
    typeof window !== "undefined" &&
    window.matchMedia("(pointer: coarse)").matches;
  const nav = navigator as Navigator & {
    canShare?: (data: ShareData) => boolean;
    share?: (data: ShareData) => Promise<void>;
  };
  if (
    coarse &&
    typeof nav.canShare === "function" &&
    typeof nav.share === "function"
  ) {
    try {
      if (nav.canShare({ files: [file] })) {
        await nav.share({ files: [file] });
        return "shared";
      }
    } catch (e) {
      if (isAbort(e)) throw new ExportCancelled();
    }
  }

  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.rel = "noopener";
  a.style.display = "none";
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 2500);
  return "downloaded";
}

export async function saveMarkdown(title: string, body: string) {
  const filename = noteFileName(title);
  const blob = new Blob([body], { type: "text/markdown;charset=utf-8" });
  return saveFile(blob, filename);
}

export function nameFromResponse(res: Response, fallback: string): string {
  return filenameFromDisposition(res.headers.get("Content-Disposition")) || fallback;
}
