// Builds vendor/mermaid/mermaid.min.js, as Mermaid's own build makes it: one script that sets window.mermaid.
// Run: npm ci --ignore-scripts && npm run build
import { build } from "esbuild";

await build({
  stdin: { contents: 'import mermaid from "mermaid"; globalThis.mermaid = mermaid;', resolveDir: import.meta.dirname },
  outfile: new URL("../../core/internal/web/ui/static/vendor/mermaid/mermaid.min.js", import.meta.url).pathname,
  bundle: true,
  minify: true,
  format: "iife",
  target: "es2022",
  legalComments: "inline",
});
