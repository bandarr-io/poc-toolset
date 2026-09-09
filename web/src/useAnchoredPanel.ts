import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";

const VIEWPORT_MARGIN = 8;
const TRIGGER_GAP = 4;

/**
 * Drives a dropdown panel that is portaled to the body -- `.tablewrap`'s
 * overflow would clip it otherwise -- and positioned under its trigger.
 * Closes on an outside click, Escape, scroll, or resize.
 *
 * `contentKey` re-runs placement when the panel's contents change size, since
 * the flip-above decision depends on the rendered height.
 */
export function useAnchoredPanel({ minWidth = 220, contentKey }: {
  minWidth?: number;
  contentKey?: unknown;
} = {}) {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const [style, setStyle] = useState({ top: 0, left: 0, width: minWidth });

  const place = useCallback(() => {
    const trigger = triggerRef.current;
    if (!trigger) return;
    const box = trigger.getBoundingClientRect();
    const width = Math.max(box.width, minWidth);

    let left = box.left;
    if (left + width > window.innerWidth - VIEWPORT_MARGIN) {
      left = Math.max(VIEWPORT_MARGIN, window.innerWidth - width - VIEWPORT_MARGIN);
    }

    let top = box.bottom + TRIGGER_GAP;
    const height = panelRef.current?.offsetHeight ?? 0;
    const overflowsBelow = height > 0 && top + height > window.innerHeight - VIEWPORT_MARGIN;
    const fitsAbove = box.top - TRIGGER_GAP - height > VIEWPORT_MARGIN;
    if (overflowsBelow && fitsAbove) top = box.top - TRIGGER_GAP - height;

    setStyle({ top, left, width });
  }, [minWidth]);

  useLayoutEffect(() => {
    if (open) place();
  }, [open, place, contentKey]);

  useEffect(() => {
    if (!open) return;
    function onPointerDown(e: MouseEvent) {
      const target = e.target as Node;
      if (triggerRef.current?.contains(target) || panelRef.current?.contains(target)) return;
      setOpen(false);
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    window.addEventListener("scroll", place, true);
    window.addEventListener("resize", place);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("scroll", place, true);
      window.removeEventListener("resize", place);
    };
  }, [open, place]);

  return { open, setOpen, triggerRef, panelRef, style };
}
