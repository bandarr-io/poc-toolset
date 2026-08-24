import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { ErrorBoundary, installErrorReporting } from "./ErrorBoundary";
// Inter 400/600/700, bundled locally (CONSTRAINTS.md: no CDN, no external fonts).
// The design system's Matter is not licensable; Inter is its named substitute.
import "@fontsource/inter/400.css";
import "@fontsource/inter/600.css";
import "@fontsource/inter/700.css";
import "./styles.css";

installErrorReporting();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ErrorBoundary>
      <App />
    </ErrorBoundary>
  </StrictMode>,
);
