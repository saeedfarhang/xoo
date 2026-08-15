export type MdRange = { start: number; end: number };
export type MdPatch = { value: string; start: number; end: number };

export type MdCommand =
  | "bold"
  | "italic"
  | "strike"
  | "code"
  | "codeblock"
  | "link"
  | "h1"
  | "h2"
  | "h3"
  | "quote"
  | "ul"
  | "ol"
  | "task"
  | "hr"
  | "table";

function lineStart(value: string, pos: number): number {
  return value.lastIndexOf("\n", pos - 1) + 1;
}

function lineEnd(value: string, pos: number): number {
  const i = value.indexOf("\n", pos);
  return i < 0 ? value.length : i;
}

function blockRange(value: string, start: number, end: number): MdRange {
  return {
    start: lineStart(value, start),
    end: lineEnd(value, Math.max(end, start)),
  };
}

function wrapInline(
  value: string,
  start: number,
  end: number,
  open: string,
  close = open,
  placeholder = "text",
): MdPatch {
  const selected = value.slice(start, end);
  if (
    start >= open.length &&
    value.slice(start - open.length, start) === open &&
    value.slice(end, end + close.length) === close
  ) {
    return {
      value:
        value.slice(0, start - open.length) +
        selected +
        value.slice(end + close.length),
      start: start - open.length,
      end: start - open.length + selected.length,
    };
  }
  if (
    selected.startsWith(open) &&
    selected.endsWith(close) &&
    selected.length >= open.length + close.length
  ) {
    const inner = selected.slice(open.length, selected.length - close.length);
    return {
      value: value.slice(0, start) + inner + value.slice(end),
      start,
      end: start + inner.length,
    };
  }
  const inner = selected || placeholder;
  const next = value.slice(0, start) + open + inner + close + value.slice(end);
  const innerStart = start + open.length;
  return {
    value: next,
    start: innerStart,
    end: innerStart + inner.length,
  };
}

const LIST_RE = /^(\s*)(?:[-*+]\s+(?:\[[ xX]\]\s+)?|\d+\.\s+|>\s+)/;

function stripLineDecor(line: string): string {
  return line
    .replace(/^(\s*)#{1,6}\s+/, "$1")
    .replace(LIST_RE, "$1");
}

function mapLines(
  value: string,
  start: number,
  end: number,
  map: (line: string, index: number) => string,
): MdPatch {
  const block = blockRange(value, start, end);
  const chunk = value.slice(block.start, block.end);
  const lines = chunk.split("\n");
  const nextChunk = lines.map(map).join("\n");
  return {
    value: value.slice(0, block.start) + nextChunk + value.slice(block.end),
    start: block.start,
    end: block.start + nextChunk.length,
  };
}

function togglePrefix(
  value: string,
  start: number,
  end: number,
  test: (line: string) => boolean,
  apply: (bare: string, index: number) => string,
): MdPatch {
  const block = blockRange(value, start, end);
  const lines = value.slice(block.start, block.end).split("\n");
  const allOn = lines.every((line) => !line.trim() || test(line));
  return mapLines(value, start, end, (line, i) => {
    if (!line.trim()) return line;
    const bare = stripLineDecor(line);
    if (allOn) return bare;
    return apply(bare, i);
  });
}

function heading(value: string, start: number, end: number, level: 1 | 2 | 3) {
  const marks = "#".repeat(level) + " ";
  const re = new RegExp(`^(\\s*)#{${level}}\\s+`);
  return togglePrefix(
    value,
    start,
    end,
    (line) => re.test(line),
    (bare) => marks + bare.replace(/^\s+/, ""),
  );
}

function insertAtLineStart(
  value: string,
  start: number,
  snippet: string,
): MdPatch {
  const ls = lineStart(value, start);
  const atBlank = value.slice(ls, lineEnd(value, start)).trim() === "";
  const prefix = atBlank || ls === start ? "" : "\n";
  const suffix = value.slice(start).startsWith("\n") ? "" : "\n";
  const insert = prefix + snippet + suffix;
  const pos = ls === start && atBlank ? start : start + prefix.length;
  return {
    value: value.slice(0, start) + insert + value.slice(start),
    start: pos,
    end: pos + snippet.length,
  };
}

export function applyMdCommand(
  value: string,
  range: MdRange,
  command: MdCommand,
  linkUrl?: string,
): MdPatch {
  const { start, end } = range;
  switch (command) {
    case "bold":
      return wrapInline(value, start, end, "**");
    case "italic":
      return wrapInline(value, start, end, "*");
    case "strike":
      return wrapInline(value, start, end, "~~");
    case "code":
      return wrapInline(value, start, end, "`", "`", "code");
    case "codeblock": {
      const selected = value.slice(start, end) || "code";
      const block = `\`\`\`\n${selected}\n\`\`\``;
      return {
        value: value.slice(0, start) + block + value.slice(end),
        start: start + 4,
        end: start + 4 + selected.length,
      };
    }
    case "link": {
      const selected = value.slice(start, end) || "text";
      const url =
        linkUrl ||
        (/^https?:\/\//i.test(selected) ? selected : "https://");
      const label = /^https?:\/\//i.test(selected) ? "link" : selected;
      const snippet = `[${label}](${url})`;
      const urlStart = start + label.length + 3;
      return {
        value: value.slice(0, start) + snippet + value.slice(end),
        start: urlStart,
        end: urlStart + url.length,
      };
    }
    case "h1":
      return heading(value, start, end, 1);
    case "h2":
      return heading(value, start, end, 2);
    case "h3":
      return heading(value, start, end, 3);
    case "quote":
      return togglePrefix(
        value,
        start,
        end,
        (line) => /^\s*>\s/.test(line),
        (bare) => "> " + bare.replace(/^\s+/, ""),
      );
    case "ul":
      return togglePrefix(
        value,
        start,
        end,
        (line) => /^\s*[-*+]\s+(?!\[[ xX]\])/.test(line),
        (bare) => "- " + bare.replace(/^\s+/, ""),
      );
    case "ol":
      return togglePrefix(
        value,
        start,
        end,
        (line) => /^\s*\d+\.\s+/.test(line),
        (bare, i) => `${i + 1}. ` + bare.replace(/^\s+/, ""),
      );
    case "task":
      return togglePrefix(
        value,
        start,
        end,
        (line) => /^\s*[-*+]\s+\[[ xX]\]\s+/.test(line),
        (bare) => "- [ ] " + bare.replace(/^\s+/, ""),
      );
    case "hr":
      return insertAtLineStart(value, start, "---");
    case "table":
      return insertAtLineStart(
        value,
        start,
        "| Column | Column |\n| --- | --- |\n|  |  |",
      );
    default:
      return { value, start, end };
  }
}

export function indentLines(
  value: string,
  start: number,
  end: number,
  outdent: boolean,
): MdPatch {
  return mapLines(value, start, end, (line) => {
    if (outdent) return line.replace(/^ {1,2}/, "").replace(/^\t/, "");
    return line.trim() ? "  " + line : line;
  });
}

export function continueMarkdownList(
  value: string,
  cursor: number,
): MdPatch | null {
  const ls = lineStart(value, cursor);
  const le = lineEnd(value, cursor);
  if (cursor < ls || cursor > le) return null;
  const line = value.slice(ls, le);
  const m = line.match(
    /^(\s*)((?:[-*+]\s+\[[ xX]\]\s+)|(?:[-*+]\s+)|(?:\d+\.\s+)|(?:>\s+))(.*)$/,
  );
  if (!m) return null;
  const indent = m[1];
  let marker = m[2];
  const rest = m[3];
  if (rest.trim() === "" && cursor >= le) {
    const next = value.slice(0, ls) + value.slice(le);
    return { value: next, start: ls, end: ls };
  }
  const ol = marker.match(/^(\d+)\. $/);
  if (ol) marker = `${Number(ol[1]) + 1}. `;
  if (/^[-*+]\s+\[[ xX]\]\s+$/.test(marker)) marker = "- [ ] ";
  const insert = `\n${indent}${marker}`;
  const next = value.slice(0, cursor) + insert + value.slice(cursor);
  const pos = cursor + insert.length;
  return { value: next, start: pos, end: pos };
}
