export function noteFileName(title: string): string {
  return `${safeSegment(title, "Untitled")}.md`;
}

export function zipFileName(title: string): string {
  return `${safeSegment(title, "Workspace")}.zip`;
}

export function safeSegment(name: string, fallback: string): string {
  const cleaned = Array.from(name.trim())
    .map((ch) => {
      const code = ch.codePointAt(0) ?? 0;
      if (code < 32 || code === 127) return "";
      if (`/\\:*?"<>|`.includes(ch)) return "-";
      return ch;
    })
    .join("")
    .replace(/^[.\s]+|[.\s]+$/g, "");
  if (!cleaned || cleaned === "." || cleaned === "..") return fallback;
  const runes = Array.from(cleaned);
  const trimmed =
    runes.length > 80 ? runes.slice(0, 80).join("").replace(/^[.\s]+|[.\s]+$/g, "") : cleaned;
  return trimmed || fallback;
}

export function filenameFromDisposition(header: string | null): string {
  if (!header) return "";
  const star = /filename\*=(?:UTF-8'')?([^;]+)/i.exec(header);
  if (star?.[1]) {
    try {
      return decodeURIComponent(star[1].trim().replace(/^"(.*)"$/, "$1"));
    } catch {
      /* ignore */
    }
  }
  const plain = /filename="([^"]+)"/i.exec(header) || /filename=([^;]+)/i.exec(header);
  return plain?.[1]?.trim() || "";
}
