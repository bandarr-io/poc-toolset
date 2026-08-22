import { useEffect, useState } from "react";

/**
 * Hash routing, hand-rolled. Three routes do not justify a router dependency,
 * and a hash route needs no server-side rewrite rules.
 */
export function useHashRoute(): [string, (to: string) => void] {
  const [hash, setHash] = useState(() => window.location.hash.slice(1) || "/");
  useEffect(() => {
    const onChange = () => setHash(window.location.hash.slice(1) || "/");
    window.addEventListener("hashchange", onChange);
    return () => window.removeEventListener("hashchange", onChange);
  }, []);
  const navigate = (to: string) => {
    window.location.hash = to;
  };
  return [hash, navigate];
}
