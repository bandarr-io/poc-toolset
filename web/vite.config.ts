import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The build output is embedded into the Go binary, so everything must be a
// relative, self-contained asset. No CDN, no external fonts (CONSTRAINTS.md).
export default defineConfig({
  plugins: [react()],
  base: "./",
  // Built straight into the Go package that embeds it: //go:embed cannot
  // reference a parent directory, so the output has to live beside the .go file.
  build: { outDir: "../internal/webui/dist", emptyOutDir: true },
  server: {
    // `npm run dev` proxies the API to the Go server so the frontend can be
    // iterated on with hot reload.
    proxy: { "/api": "http://localhost:8080" },
  },
});
