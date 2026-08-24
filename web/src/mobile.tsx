import { useEffect, useState, type ReactNode } from "react";

/**
 * The phone breakpoint. Below this, tables become card lists and detail
 * editing moves into full-screen sheets. Tracks live so rotation and window
 * resizing re-render correctly. The app supports widths down to 320px.
 */
// ?narrow on the URL forces the phone layouts at any width -- for demos and
// for exercising the narrow code paths from a desktop.
const forced = new URLSearchParams(window.location.search).has("narrow");

export function useNarrow(bp = 640): boolean {
  const [narrow, setNarrow] = useState(() => forced || window.matchMedia(`(max-width: ${bp}px)`).matches);
  useEffect(() => {
    const mq = window.matchMedia(`(max-width: ${bp}px)`);
    const onChange = () => setNarrow(forced || mq.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, [bp]);
  return narrow;
}

/**
 * A full-screen sheet for phone detail views: header with title and close,
 * scrollable body. Escape and the × both close; body scroll is locked while
 * open so the page underneath stays put.
 */
export function Sheet({ title, onClose, children }: {
  title: ReactNode; onClose: () => void; children: ReactNode;
}) {
  useEffect(() => {
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", esc);
    return () => {
      document.body.style.overflow = prev;
      window.removeEventListener("keydown", esc);
    };
  }, [onClose]);

  return (
    // On phones the panel fills the screen; on desktop the same component is
    // a centered modal over a backdrop, and clicking the backdrop closes it.
    <div className="sheet" role="dialog" aria-modal="true"
      onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <div className="sheet-panel">
        <div className="sheet-head">
          <div className="sheet-title">{title}</div>
          <button className="sheet-close" onClick={onClose} aria-label="Close">✕</button>
        </div>
        <div className="sheet-body">{children}</div>
      </div>
    </div>
  );
}
