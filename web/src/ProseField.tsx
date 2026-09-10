import { useEffect, useRef, useState, type FormEvent, type MouseEvent, type ReactNode } from "react";
import { EditorContent, useEditor } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import {
  looksLikeHTML, normalizeHref, persistHTML, sanitizeHTML, splitProse, toEditorHTML,
} from "./prose";

const extensions = [
  StarterKit.configure({
    heading: false,
    codeBlock: false,
    code: false,
    blockquote: false,
    horizontalRule: false,
    link: {
      openOnClick: false,
      autolink: true,
      linkOnPaste: true,
      markdownLinks: true,
      defaultProtocol: "https",
      protocols: ["http", "https", "mailto"],
      HTMLAttributes: { target: "_blank", rel: "noopener noreferrer" },
      isAllowedUri: (url, ctx) => {
        if (!ctx.defaultValidate(url)) return false;
        return normalizeHref(url) != null;
      },
    },
  }),
];

/** Clickable rendering of stored prose (HTML, or markdown links + bare URLs). */
export function Prose({ text }: { text: string }) {
  if (!text) return null;
  if (looksLikeHTML(text)) {
    return <span className="prose-html" dangerouslySetInnerHTML={{ __html: sanitizeHTML(text) }} />;
  }
  return (
    <>
      {splitProse(text).map((p, i) => {
        const chunks = p.text.split("\n");
        const body = chunks.map((c, j) => (
          <span key={j}>{j > 0 && <br />}{c}</span>
        ));
        if (p.href) {
          return (
            <a key={i} href={p.href} target="_blank" rel="noopener noreferrer">{body}</a>
          );
        }
        return <span key={i}>{body}</span>;
      })}
    </>
  );
}

/**
 * Description / demo plan / notes: a TipTap editor that stores a small HTML
 * allowlist in the existing text column. Toolbar formatting + ⌘K / Ctrl+K
 * for links. Saves on blur, like the rest of the row.
 */
export default function ProseField({
  label, value, readOnly, onSave, onChange,
}: {
  label: string; value: string; readOnly: boolean;
  onSave: (v: string) => void;
  /** Keeps explicit-submit forms current without changing the save-on-blur default. */
  onChange?: (v: string) => void;
}) {
  if (readOnly) {
    return (
      <div className="prose-field">
        <label>{label}</label>
        <div className="prose-view">{value ? <Prose text={value} /> : <span className="muted">—</span>}</div>
      </div>
    );
  }
  return <RichEditor label={label} value={value} onSave={onSave} onChange={onChange} />;
}

function RichEditor({
  label, value, onSave, onChange,
}: {
  label: string; value: string;
  onSave: (v: string) => void;
  onChange?: (v: string) => void;
}) {
  const rootRef = useRef<HTMLDivElement>(null);
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkVal, setLinkVal] = useState("");
  const linkInput = useRef<HTMLInputElement>(null);
  const openLinkRef = useRef<() => void>(() => {});
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  const editor = useEditor({
    extensions,
    content: toEditorHTML(value),
    shouldRerenderOnTransaction: true,
    onUpdate({ editor: current }) {
      onChangeRef.current?.(persistHTML(current.getHTML(), current.isEmpty));
    },
    editorProps: {
      attributes: { class: "prose-pm", "aria-label": label },
      handleKeyDown(_view, event) {
        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
          event.preventDefault();
          openLinkRef.current();
          return true;
        }
        return false;
      },
    },
  }, []);

  useEffect(() => {
    if (!editor || editor.isDestroyed || editor.isFocused) return;
    const incoming = persistHTML(toEditorHTML(value), !value.trim());
    const current = persistHTML(editor.getHTML(), editor.isEmpty);
    if (incoming === current) return;
    editor.commands.setContent(toEditorHTML(value), { emitUpdate: false });
  }, [value, editor]);

  useEffect(() => {
    if (linkOpen) linkInput.current?.focus();
  }, [linkOpen]);

  function save() {
    if (!editor) return;
    const next = persistHTML(editor.getHTML(), editor.isEmpty);
    if (next !== value) onSave(next);
  }

  function openLink() {
    if (!editor) return;
    const prev = (editor.getAttributes("link").href as string | undefined) ?? "";
    setLinkVal(prev);
    setLinkOpen(true);
  }
  openLinkRef.current = openLink;

  function applyLink(e?: FormEvent) {
    e?.preventDefault();
    if (!editor) return;
    const href = normalizeHref(linkVal);
    if (!href) {
      editor.chain().focus().extendMarkRange("link").unsetLink().run();
    } else if (editor.state.selection.empty && !editor.isActive("link")) {
      const labelText = href.replace(/^https?:\/\//, "").replace(/\/$/, "") || href;
      editor.chain().focus().insertContent([
        { type: "text", text: " " },
        { type: "text", text: labelText, marks: [{ type: "link", attrs: { href, target: "_blank" } }] },
      ]).run();
    } else {
      editor.chain().focus().extendMarkRange("link").setLink({ href, target: "_blank" }).run();
    }
    setLinkOpen(false);
  }

  function onEditorBlur() {
    requestAnimationFrame(() => {
      const active = document.activeElement;
      if (rootRef.current && active && rootRef.current.contains(active)) return;
      setLinkOpen(false);
      save();
    });
  }

  function keepSelection(e: MouseEvent) {
    e.preventDefault();
  }

  if (!editor) {
    return (
      <div className="prose-field">
        <label>{label}</label>
        <div className="prose-shell prose-shell-loading" />
      </div>
    );
  }

  return (
    <div className="prose-field" ref={rootRef}>
      <label>{label}</label>
      <div className="prose-shell">
        <div className="prose-toolbar" role="toolbar" aria-label={`${label} formatting`}>
          <Tb on={editor.isActive("bold")}
            onMouseDown={keepSelection} onClick={() => editor.chain().focus().toggleBold().run()}
            title="Bold">B</Tb>
          <Tb on={editor.isActive("italic")}
            onMouseDown={keepSelection} onClick={() => editor.chain().focus().toggleItalic().run()}
            title="Italic"><em>I</em></Tb>
          <Tb on={editor.isActive("underline")}
            onMouseDown={keepSelection} onClick={() => editor.chain().focus().toggleUnderline().run()}
            title="Underline"><span className="prose-tb-u">U</span></Tb>
          <span className="prose-tb-gap" />
          <Tb on={editor.isActive("bulletList")}
            onMouseDown={keepSelection} onClick={() => editor.chain().focus().toggleBulletList().run()}
            title="Bulleted list">
            <ListIcon />
          </Tb>
          <Tb on={editor.isActive("orderedList")}
            onMouseDown={keepSelection} onClick={() => editor.chain().focus().toggleOrderedList().run()}
            title="Numbered list">
            <NumListIcon />
          </Tb>
          <span className="prose-tb-gap" />
          <Tb on={editor.isActive("link") || linkOpen} wide
            onMouseDown={keepSelection} onClick={openLink}
            title="Link (⌘K or Ctrl+K)">Link</Tb>
        </div>
        {linkOpen && (
          <form className="prose-linkbar" onSubmit={applyLink}>
            <input ref={linkInput} value={linkVal} placeholder="https://"
              aria-label="Link URL"
              onChange={(e) => setLinkVal(e.target.value)}
              onKeyDown={(e) => { if (e.key === "Escape") { e.preventDefault(); setLinkOpen(false); editor.chain().focus().run(); } }}
            />
            <button type="submit" className="square">Apply</button>
            {editor.isActive("link") && (
              <button type="button" className="square"
                onClick={() => { editor.chain().focus().extendMarkRange("link").unsetLink().run(); setLinkOpen(false); }}>
                Remove
              </button>
            )}
          </form>
        )}
        <EditorContent editor={editor} onBlur={onEditorBlur} />
      </div>
    </div>
  );
}

function Tb({
  on, wide, title, children, onMouseDown, onClick,
}: {
  on?: boolean; wide?: boolean; title: string; children: ReactNode;
  onMouseDown: (e: MouseEvent) => void; onClick: () => void;
}) {
  return (
    <button type="button" className={`prose-tb${wide ? " prose-tb-wide" : ""}${on ? " is-on" : ""}`}
      aria-pressed={!!on} title={title}
      onMouseDown={onMouseDown} onClick={onClick}>
      {children}
    </button>
  );
}

function ListIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
      strokeWidth="1.5" strokeLinecap="round" aria-hidden>
      <path d="M6 4h7.5M6 8h7.5M6 12h7.5" />
      <circle cx="3" cy="4" r="1" fill="currentColor" stroke="none" />
      <circle cx="3" cy="8" r="1" fill="currentColor" stroke="none" />
      <circle cx="3" cy="12" r="1" fill="currentColor" stroke="none" />
    </svg>
  );
}

function NumListIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
      strokeWidth="1.5" strokeLinecap="round" aria-hidden>
      <path d="M6.5 4h7M6.5 8h7M6.5 12h7" />
      <path d="M2.2 2.8v3" />
      <path d="M2.2 9.2h2.2c0 1.4-2.2 1.7-2.2 2.8h2.4" />
    </svg>
  );
}
