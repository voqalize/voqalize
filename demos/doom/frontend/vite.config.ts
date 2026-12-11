import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { avatarRuntime } from "../../shared/avatar-runtime.mjs";
import { noDaily } from "../../shared/no-daily.mjs";

// An Audience with Doom: a self-contained single-page app, built under the base
// `/demos/doom/` so the assembled site serves it at `https://<host>/demos/doom`.
// Unlisted: no gallery card, `noindex` in index.html.
export default defineConfig({
  base: "/demos/doom/",
  // the gallery's favicon, from its one place (see the kiosk demo's config)
  publicDir: "../../public",
  plugins: [react(), avatarRuntime(), noDaily()],
  build: {
    // voice-ui-kit's scoped stylesheet is authored with native CSS nesting
    cssTarget: "chrome112",
    // the scene is three.js plus the look's own modules; one chunk, loaded behind the gate
    chunkSizeWarningLimit: 1600,
  },
  server: {
    allowedHosts: [".local.voqalize.com"],
    fs: { allow: ["..", "../../shared", "../../../sdk/js/stage"] },
    proxy: {
      "/api": {
        target: process.env.VOQALIZE_API_TARGET ?? "http://localhost:8274",
        changeOrigin: true,
      },
    },
  },
});
