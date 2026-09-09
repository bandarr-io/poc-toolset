import { useEffect, useRef, useState } from "react";
import { api, type SearchHit } from "./api";

/** Which tab a hit lands on. */
const KIND_TAB: Record<SearchHit["kind"], string> = {
  poc: "scorecard", requirement: "requirements", use_case: "usecases",
  meeting: "timeline", question: "questions", action: "timeline",
};
const KIND_LABEL: Record<SearchHit["kind"], string> = {
  poc: "Engagement", requirement: "Requirement", use_case: "Use case",
  meeting: "Meeting", question: "Question", action: "Action",
};

/**
 * Cross-engagement search in the rail. Scoping happens server-side: staff
 * search the engagements they belong to, customers exactly their one.
 */
export default function SearchBox({ onOpen }: { onOpen: (pocId: string, tab: string) => void }) {
  const [q, setQ] = useState("");
  const [hits, setHits] = useState<SearchHit[]>([]);
  const [open, setOpen] = useState(false);
  const seq = useRef(0);

  useEffect(() => {
    const trimmed = q.trim();
    if (trimmed.length < 2) {
      setHits([]);
      setOpen(false);
      return;
    }
    const mine = ++seq.current;
    const t = window.setTimeout(() => {
      api.search(trimmed).then((h) => {
        if (seq.current === mine) {
          setHits(h);
          setOpen(true);
        }
      }).catch(() => {});
    }, 200);
    return () => window.clearTimeout(t);
  }, [q]);

  function pick(h: SearchHit) {
    setQ("");
    setOpen(false);
    onOpen(h.poc_id, KIND_TAB[h.kind]);
  }

  const inputRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      const typing = /^(INPUT|TEXTAREA|SELECT)$/.test((e.target as HTMLElement)?.tagName ?? "");
      if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) {
        e.preventDefault();
        inputRef.current?.focus();
      }
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);

  return (
    <div className="searchbox">
      <input ref={inputRef} placeholder="Search…  ( / or ⌘K )" value={q}
        onChange={(e) => setQ(e.target.value)}
        onKeyDown={(e) => { if (e.key === "Escape") { setQ(""); setOpen(false); } }} />
      {open && (
        <div className="search-results">
          {hits.length === 0 ? (
            <div className="small muted" style={{ padding: 10 }}>Nothing matches.</div>
          ) : (
            hits.map((h, i) => (
              <button key={i} className="search-hit" onClick={() => pick(h)}>
                <span className="pill">{KIND_LABEL[h.kind]}</span>
                <span className="grow" style={{ overflow: "hidden", textOverflow: "ellipsis" }}>
                  {h.title}
                </span>
                <span className="small muted">
                  {h.poc_name}{h.sub && h.kind !== "poc" ? ` · ${h.sub}` : ""}
                </span>
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}
