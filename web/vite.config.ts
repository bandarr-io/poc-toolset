import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

// One id per web build, baked into the bundle as __POCD_BUILD__ and written
// to dist/build.txt for the server to serve as X-Pocd-Build. A browser
// running a bundle whose id disagrees with the server's reloads itself --
// the cure for tabs that sit open across deploys and keep running old code.
const buildID = Date.now().toString(36);
function stampBuild(outDir: string): Plugin {
  return {
    name: "pocd-build-stamp",
    closeBundle() { writeFileSync(join(outDir, "build.txt"), buildID); },
  };
}

// The build output is embedded into the Go binary, so everything must be a
// relative, self-contained asset. No CDN, no external fonts (CONSTRAINTS.md).
export default defineConfig({
  plugins: [react(), stampBuild("../internal/webui/dist")],
  define: { __POCD_BUILD__: JSON.stringify(buildID) },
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
