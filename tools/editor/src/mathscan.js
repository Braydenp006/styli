// Finds maths in Markdown text by the same rules as the Go renderer that draws the Read view
// (core/internal/mdrender/math.go), so Document view and Read view agree on what is maths.
// Plain functions on strings: no editor and no browser needed, which keeps them easy to test.
//
// Inline rules follow Pandoc, so prices are not maths: the opening $ must be followed by a
// non-space, the closing $ must follow a non-space and must not be followed by a digit.
// "costs $5 and $10" stays text. $$...$$ inside a line is display maths. A block is a line
// that starts with $$ and a later line that ends with $$, before any blank line.

export const MAX_INLINE = 1000; // the Go side's maxInline: longer runs stay text
export const MAX_BLOCK_LINES = 100; // and maxBlockLines

const isSpace = (c) => c === " " || c === "\t" || c === "\n" || c === "\r";
const isDigit = (c) => c >= "0" && c <= "9";
const PUNCT = /[!-/:-@[-`{-~]/; // ASCII punctuation: a backslash before one of these escapes it

// mathAt reads maths starting at text[0] (which must be "$"), or returns null.
function mathAt(text) {
  if (text.length < 2 || text[0] !== "$") return null;
  if (text[1] === "$") {
    const end = text.indexOf("$$", 2);
    return end > 2 ? { len: end + 2, tex: text.slice(2, end), display: true } : null;
  }
  if (isSpace(text[1])) return null;
  for (let i = 1; i < text.length; i++) {
    if (text[i] === "\\") { i++; continue; } // an escaped character, including \$, never closes the maths
    if (text[i] === "$" && !isSpace(text[i - 1]) && !(i + 1 < text.length && isDigit(text[i + 1]))) {
      return { len: i + 1, tex: text.slice(1, i), display: false };
    }
  }
  return null;
}

// inlineMath lists the maths in one line of text: [{ from, to, tex, display }], offsets into line.
export function inlineMath(line) {
  const out = [];
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (c === "\\" && PUNCT.test(line[i + 1] || "")) { i++; continue; } // \$ is a dollar sign
    if (c !== "$") continue;
    const m = mathAt(line.slice(i, i + MAX_INLINE));
    if (m) {
      out.push({ from: i, to: i + m.len, tex: m.tex, display: m.display });
      i += m.len - 1;
    }
  }
  return out;
}

// A quote's ">" marks and the indent in front of a line's own text.
function strip(line) {
  const m = /^(?:\s*>\s?)*\s*/.exec(line);
  return line.slice(m[0].length);
}

// blockMath lists the display blocks in an array of lines: [{ first, last, tex }], line indexes
// from 0. isCode(i) says whether line i is inside code, where nothing is maths.
export function blockMath(lines, isCode = () => false) {
  const out = [];
  for (let i = 0; i < lines.length; i++) {
    const rest = strip(lines[i]).trimEnd();
    if (!rest.startsWith("$$") || rest.indexOf("$$", 2) >= 0 || isCode(i)) continue; // "$$ x $$" on one line is inline
    let last = -1;
    for (let j = i + 1; j < lines.length && j - i <= MAX_BLOCK_LINES; j++) {
      const t = lines[j].replace(/^>/, "").trim(); // as the Go side's hasClosing does
      if (!t) break; // a blank line ends the search: a stray $$ never swallows the note
      if (t.endsWith("$$")) { last = j; break; }
    }
    if (last < 0) continue;
    const tex = [];
    const head = rest.slice(2).trim();
    if (head) tex.push(head);
    for (let j = i + 1; j < last; j++) tex.push(strip(lines[j]).trimEnd());
    const tail = strip(lines[last]).trimEnd().slice(0, -2).trimEnd();
    if (tail.trim()) tex.push(tail);
    out.push({ first: i, last, tex: tex.join("\n") });
    i = last;
  }
  return out;
}
