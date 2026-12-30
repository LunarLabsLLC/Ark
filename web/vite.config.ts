import { copyFileSync, readFileSync } from "node:fs";
import { join } from "node:path";
import optimizeLocales from "@react-aria/optimize-locales-plugin";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { sprite } from "./scripts/icons.ts";

export default defineConfig({
  plugins: [
    react(),
    optimizeLocales.vite({ locales: ["en-US"] }),
    {
      name: "ark-assets",
      writeBundle({ dir }) {
        if (dir)
          for (const name of ["sign-in", "invite", "account"])
            copyFileSync(join(dir, "index.html"), join(dir, name));
      },
      generateBundle() {
        this.emitFile({ type: "asset", fileName: "icons.svg", source: sprite() });
        for (const [name, path] of Object.entries({
          Archivo: "../packages/brand/design/fonts/Archivo-OFL.txt",
          Inter: "../packages/brand/design/fonts/Inter-OFL.txt",
          JetBrainsMono: "node_modules/@fontsource-variable/jetbrains-mono/LICENSE",
          Phosphor: "../packages/brand/tools/phosphor/LICENSE",
        })) {
          this.emitFile({ type: "asset", fileName: `licenses/${name}.txt`, source: readFileSync(path) });
        }
      },
    },
  ],
  build: {
    outDir: "../backend/internal/webapp/bundle/dist",
    emptyOutDir: true,
    assetsInlineLimit: 0,
  },
});
