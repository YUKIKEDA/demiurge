import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { viteSingleFile } from "vite-plugin-singlefile";

export default defineConfig({
  server: { fs: { allow: [".", "../docs/phase-0"] } },
  plugins: [
    svelte(),
    {
      name: "standalone-entry",
      apply: "build",
      // Classic inline scripts run immediately. Put the entry after its mount point.
      transformIndexHtml(html) {
        const entry = /<script type="module"[^>]* src="([^"]+)"[^>]*><\/script>/;
        const match = entry.exec(html);
        if (!match) throw new Error("Missing prototype entry");
        return html
          .replace(entry, "")
          .replace("</body>", `<script src="${match[1]}"></script></body>`);
      },
    },
    viteSingleFile(),
  ],
  build: {
    target: "es2020",
    modulePreload: false,
    rollupOptions: { output: { format: "iife" } },
  },
});
