import { useEffect, useRef, useState } from "react";

/**
 * Two-click delete: the first click arms the button ("Sure?"), the second
 * executes. Disarms itself after a moment. A native confirm() would do the
 * same job with a modal; this keeps the interaction inline and on-brand,
 * and a stray click costs nothing.
 */
export default function ConfirmButton({
  onConfirm, children, armedLabel = "Sure?", className = "link danger", title,
}: {
  onConfirm: () => void;
  children: React.ReactNode;
  armedLabel?: string;
  className?: string;
  title?: string;
}) {
  const [armed, setArmed] = useState(false);
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  function click(e: React.MouseEvent) {
    e.stopPropagation();
    if (!armed) {
      setArmed(true);
      timer.current = window.setTimeout(() => setArmed(false), 3000);
      return;
    }
    window.clearTimeout(timer.current);
    setArmed(false);
    onConfirm();
  }

  return (
    <button type="button" className={className} title={title}
      style={armed ? { color: "var(--bad)", fontWeight: 600 } : undefined}
      onClick={click}>
      {armed ? armedLabel : children}
    </button>
  );
}
