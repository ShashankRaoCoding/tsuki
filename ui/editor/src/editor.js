// tsuki's notes editor: Markdown that styles itself as you type. Marks are
// hidden until the cursor touches them, so a note stays plain text.
// Trimmed from kenrei's ui/editor/src/editor.js. Build with `npm run build`.

import { EditorState } from "@codemirror/state";
import { EditorView, Decoration, ViewPlugin, WidgetType, keymap, drawSelection, placeholder, tooltips } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { markdown, markdownLanguage, insertNewlineContinueMarkupCommand, deleteMarkupBackward } from "@codemirror/lang-markdown";
import { syntaxTree, syntaxHighlighting, HighlightStyle } from "@codemirror/language";
import { autocompletion, closeBrackets } from "@codemirror/autocomplete";
import { tags as t } from "@lezer/highlight";

const IMAGE_SRC = /^!\[([^\]]*)\]\(\s*<?([^\s)>]+)>?\s*\)$/;
class ImageWidget extends WidgetType {
  constructor(url, alt) { super(); this.url = url; this.alt = alt; }
  eq(o) { return o.url === this.url && o.alt === this.alt; }
  toDOM(view) {
    const wrap = document.createElement("span"); wrap.className = "cm-image";
    const img = document.createElement("img"); img.src = this.url; img.alt = this.alt; img.draggable = false;
    img.onload = () => view.requestMeasure();
    img.onerror = () => { wrap.textContent = "Image not found: " + (this.alt || this.url); view.requestMeasure(); };
    wrap.append(img); return wrap;
  }
  ignoreEvent() { return false; }
}
class TaskWidget extends WidgetType {
  constructor(done) { super(); this.done = done; }
  eq(o) { return o.done === this.done; }
  toDOM(view) {
    const b = document.createElement("input"); b.type = "checkbox"; b.checked = this.done; b.className = "cm-task";
    b.setAttribute("aria-label", "Done");
    b.onmousedown = (e) => e.preventDefault();
    b.onclick = (e) => {
      e.preventDefault();
      const line = view.state.doc.lineAt(view.posAtDOM(b)), m = /\[[ xX]\]/.exec(line.text);
      if (m) view.dispatch({ changes: { from: line.from + m.index + 1, to: line.from + m.index + 2, insert: this.done ? " " : "x" } });
    };
    return b;
  }
  ignoreEvent() { return true; }
}
const HIDE = new Set(["EmphasisMark", "StrikethroughMark", "LinkMark", "URL"]);
const hide = Decoration.replace({});
const touches = (sel, from, to) => sel.ranges.some((r) => r.from <= to && r.to >= from);

function build(view) {
  const { state } = view, doc = state.doc, sel = view.hasFocus ? state.selection : { ranges: [] }, out = [];
  const lineClass = (pos, cls) => out.push(Decoration.line({ class: cls }).range(doc.lineAt(pos).from));
  const each = (node, cls) => { for (let p = node.from; p <= node.to;) { const l = doc.lineAt(p); lineClass(l.from, cls); p = l.to + 1; } };
  for (const { from, to } of view.visibleRanges) syntaxTree(state).iterate({ from, to, enter: (node) => {
    const name = node.name, h = /^(ATX|Setext)Heading(\d)$/.exec(name);
    if (h) lineClass(node.from, "cm-h cm-h" + h[2]);
    if (name === "Blockquote") each(node, "cm-quote");
    if (name === "Image") {
      const m = IMAGE_SRC.exec(doc.sliceString(node.from, node.to));
      if (m) {
        const widget = new ImageWidget(m[2], m[1]);
        lineClass(node.from, "cm-imgline");
        out.push(touches(sel, node.from, node.to) ? Decoration.widget({ widget, side: 1 }).range(node.to) : Decoration.replace({ widget }).range(node.from, node.to));
      }
      return false;
    }
    if (name === "FencedCode" || name === "CodeBlock") { each(node, "cm-codeblock"); return false; }
    if (name === "InlineCode") {
      if (!touches(sel, node.from, node.to)) for (let c = node.node.firstChild; c; c = c.nextSibling) if (c.name === "CodeMark") out.push(hide.range(c.from, c.to));
      return false;
    }
    if (name === "HorizontalRule") { lineClass(node.from, "cm-hr"); if (!touches(sel, node.from, node.to)) out.push(hide.range(node.from, node.to)); }
    if (name === "HeaderMark" || name === "QuoteMark") {
      const line = doc.lineAt(node.from);
      if (!touches(sel, line.from, line.to) && (name === "QuoteMark" || node.from === line.from))
        out.push(hide.range(node.from, doc.sliceString(node.to, node.to + 1) === " " ? node.to + 1 : node.to));
    }
    if (name === "TaskMarker") {
      const line = doc.lineAt(node.from), start = line.from + /^\s*/.exec(line.text)[0].length;
      const done = /x/i.test(doc.sliceString(node.from, node.to));
      if (done) lineClass(line.from, "cm-done");
      if (!touches(sel, start, node.to)) out.push(Decoration.replace({ widget: new TaskWidget(done) }).range(start, node.to));
    }
    if (HIDE.has(name)) {
      const p = node.node.parent;
      if (p && (name === "EmphasisMark" || name === "StrikethroughMark" || p.name === "Link") && !touches(sel, p.from, p.to)) out.push(hide.range(node.from, node.to));
    }
  } });
  return Decoration.set(out, true);
}
const livePreview = ViewPlugin.fromClass(class {
  constructor(v) { this.decorations = build(v); }
  update(u) { if (u.docChanged || u.selectionSet || u.viewportChanged || u.focusChanged) this.decorations = build(u.view); }
}, { decorations: (v) => v.decorations });

const LINE_PREFIX = /^(\s*)(#{1,6}\s+|>\s?|[-*+]\s+\[[ xX]\]\s+|[-*+]\s+|\d+[.)]\s+)?/;
const SLASH = [
  { label: "Heading 1", detail: "#", prefix: "# " }, { label: "Heading 2", detail: "##", prefix: "## " },
  { label: "Heading 3", detail: "###", prefix: "### " }, { label: "Text", detail: "plain paragraph", prefix: "" },
  { label: "Bulleted list", detail: "-", prefix: "- " }, { label: "Numbered list", detail: "1.", prefix: "1. " },
  { label: "To-do", detail: "- [ ]", prefix: "- [ ] " }, { label: "Quote", detail: ">", prefix: "> " },
  { label: "Image", detail: "add a picture", image: true },
  { label: "Code block", detail: "```", block: "```\n", after: "\n```" }, { label: "Divider", detail: "---", block: "---\n", after: "" },
];
const applySlash = (cmd) => (view, _c, from, to) => {
  const start = from - 1, line = view.state.doc.lineAt(start);
  if (cmd.image) { view.dispatch({ changes: { from: start, to }, selection: { anchor: start } }); pickImage(view); return; }
  const rest = line.text.slice(0, start - line.from) + line.text.slice(to - line.from), m = LINE_PREFIX.exec(rest);
  if (cmd.prefix !== undefined) {
    const at = start - line.from, head = m[1].length + cmd.prefix.length;
    view.dispatch({ changes: { from: line.from, to: line.to, insert: m[1] + cmd.prefix + rest.slice(m[0].length) },
      selection: { anchor: line.from + (at >= m[0].length ? at - m[0].length + head : head) } });
  } else if (!rest.slice(m[0].length).trim()) {
    view.dispatch({ changes: { from: line.from, to: line.to, insert: cmd.block + cmd.after }, selection: { anchor: line.from + cmd.block.length } });
  } else {
    view.dispatch({ changes: [{ from: start, to }, { from: line.to, insert: "\n\n" + cmd.block + cmd.after }],
      selection: { anchor: line.to - (to - start) + 2 + cmd.block.length } });
  }
};
function slash(ctx) {
  const m = ctx.matchBefore(/\/[\w-]*/);
  if (!m || (m.from > 0 && !/\s/.test(ctx.state.sliceDoc(m.from - 1, m.from)))) return null;
  return { from: m.from + 1, validFor: /^[\w-]*$/, options: SLASH.map((c, i) => ({ label: c.label, detail: c.detail, apply: applySlash(c), boost: 50 - i })) };
}
const hosts = new WeakMap(); // view -> the page's upload and onError

// Uploads the pictures and writes each on its own line at the cursor.
async function addImages(view, files, at = view.state.selection.main.head) {
  const { upload, onError } = hosts.get(view), md = [];
  for (const f of files) {
    try {
      const alt = f.name.replace(/\.[a-z0-9]+$/i, "").replace(/[\[\]\\]/g, "").trim() || "image";
      md.push(`![${alt}](${await upload(f)})`);
    } catch (e) {
      onError(`Could not add ${f.name || "the picture"}: ${e.message}`);
    }
  }
  if (!md.length) return;
  at = Math.min(at, view.state.doc.length);
  const text = (at > view.state.doc.lineAt(at).from ? "\n\n" : "") + md.join("\n\n") + "\n\n";
  view.dispatch({ changes: { from: at, insert: text }, selection: { anchor: at + text.length }, scrollIntoView: true });
  view.focus();
}
const pictures = (data) => [...(data?.files || [])].filter((f) => f.type.startsWith("image/"));
// Handles a paste or drop that carries pictures; anything else is CodeMirror's.
const takePictures = (e, view, data, at) => {
  const pics = pictures(data);
  if (!pics.length) return false;
  e.preventDefault();
  addImages(view, pics, at);
  return true;
};
function pickImage(view) {
  const i = document.createElement("input");
  i.type = "file"; i.accept = "image/png,image/jpeg,image/gif,image/webp,image/bmp"; i.multiple = true;
  i.onchange = () => addImages(view, i.files);
  i.click();
}
const wrap = (mark) => (view) => {
  const { from, to } = view.state.selection.main, n = mark.length, d = view.state.doc;
  const on = d.sliceString(from - n, from) === mark && d.sliceString(to, to + n) === mark;
  view.dispatch(on ? { changes: [{ from: from - n, to: from }, { from: to, to: to + n }] }
    : { changes: [{ from, insert: mark }, { from: to, insert: mark }], selection: { anchor: from + n, head: to + n } });
  return true;
};
const muted = "#9aa3b5", gold = "#ecdca6", mono = "var(--mono)";
const look = HighlightStyle.define([
  { tag: t.strong, fontWeight: "700" }, { tag: t.emphasis, fontStyle: "italic" }, { tag: t.strikethrough, textDecoration: "line-through" },
  { tag: t.monospace, fontFamily: mono, fontSize: ".92em" }, { tag: t.link, color: gold }, { tag: t.url, color: muted },
  { tag: [t.processingInstruction, t.contentSeparator], color: muted }, { tag: t.heading, fontWeight: "700" }, { tag: t.quote, color: "#b3bbca" },
]);
const theme = EditorView.theme({
  "&": { fontSize: "16px", height: "100%" }, "&.cm-focused": { outline: "none" },
  ".cm-scroller": { fontFamily: "inherit", lineHeight: "1.65", overflow: "visible" },
  ".cm-content": { padding: "6px 0", caretColor: "#e6e8ee", minHeight: "440px" }, ".cm-line": { padding: "0" },
  ".cm-h": { lineHeight: "1.35", paddingTop: ".5em" }, ".cm-h1": { fontSize: "25px" }, ".cm-h2": { fontSize: "21px" }, ".cm-h3": { fontSize: "18px" },
  ".cm-image": { display: "block", margin: "8px 0", color: muted }, ".cm-image img": { display: "block", maxWidth: "100%", maxHeight: "480px", borderRadius: "8px" },
  ".cm-imgline .cm-widgetBuffer": { display: "none" },
  ".cm-task": { width: "18px", height: "18px", margin: "0 6px 0 0", verticalAlign: "-3px", accentColor: gold, colorScheme: "dark", cursor: "pointer" },
  ".cm-done": { color: muted, textDecoration: "line-through" },
  ".cm-quote": { boxShadow: "inset 2px 0 #465067", paddingLeft: "16px" },
  ".cm-codeblock": { fontFamily: mono, fontSize: "14px", background: "#11141b", padding: "0 12px" },
  ".cm-hr": { position: "relative" }, ".cm-hr::after": { content: '""', position: "absolute", left: 0, right: 0, top: "50%", borderTop: "1px solid #465067" },
  ".cm-placeholder": { color: muted }, ".cm-cursor": { borderLeftColor: "#e6e8ee" },
  ".cm-selectionBackground, &.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground": { background: "#3d4a66" },
  ".cm-tooltip": { background: "#252c3a", color: "#e6e8ee", border: "1px solid #465067", borderRadius: "8px", overflow: "hidden" },
  ".cm-tooltip.cm-tooltip-autocomplete > ul": { fontFamily: "inherit", fontSize: "15px", maxHeight: "330px", minWidth: "260px" },
  ".cm-tooltip.cm-tooltip-autocomplete > ul > li": { padding: "5px 14px", lineHeight: "1.4", display: "flex", justifyContent: "space-between", gap: "20px" },
  ".cm-tooltip.cm-tooltip-autocomplete > ul > li[aria-selected]": { background: "#3d4a66", color: "#fff" },
  ".cm-completionDetail": { color: "#b3bbca", fontStyle: "normal", fontFamily: mono, fontSize: "13px" }, ".cm-completionMatchedText": { textDecoration: "none", color: gold },
}, { dark: true });

window.TsukiEditor = {
  // host: { doc, onChange(text), upload(file) -> url, onError(message) }
  create(parent, host) {
    const view = new EditorView({ parent, state: EditorState.create({ doc: host.doc, extensions: [
      history(), drawSelection(), closeBrackets(), EditorView.lineWrapping, markdown({ base: markdownLanguage, addKeymap: false }),
      syntaxHighlighting(look), livePreview, theme, tooltips({ position: "absolute" }), placeholder("Write, or type / for commands"),
      autocompletion({ override: [slash], icons: false }),
      EditorView.contentAttributes.of({ "aria-label": "Note text", spellcheck: "true" }),
      keymap.of([
        // Enter continues a list, and on an empty item ends it.
        { key: "Enter", run: insertNewlineContinueMarkupCommand({ nonTightLists: false }) }, { key: "Backspace", run: deleteMarkupBackward },
        { key: "Mod-b", run: wrap("**") }, { key: "Mod-i", run: wrap("*") }, ...defaultKeymap, ...historyKeymap, indentWithTab]),
      EditorView.domEventHandlers({
        paste: (e, v) => takePictures(e, v, e.clipboardData),
        drop: (e, v) => takePictures(e, v, e.dataTransfer, v.posAtCoords({ x: e.clientX, y: e.clientY }) ?? undefined),
      }),
      EditorView.updateListener.of((u) => { if (u.docChanged) host.onChange(u.state.doc.toString()); }),
    ] }) });
    hosts.set(view, host);
    return view;
  },
};
