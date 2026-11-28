// Bundles src/editor.js into the web UI's vendor folder as one ES module.
// Run once after changing the source or upgrading a package: npm run build
import { build } from "esbuild";
const out = "../../core/internal/web/ui/static/vendor/editor/styli-editor.js";
await build({
  entryPoints: ["src/editor.js"], outfile: out, bundle: true, format: "esm",
  minify: true, target: "es2022", legalComments: "none", logLevel: "info",
});
