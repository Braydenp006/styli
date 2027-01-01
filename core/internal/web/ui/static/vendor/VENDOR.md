# Vendored files

Everything in this folder that is not Styli's own code, or built from packages as the table says, was downloaded once from
the npm registry, checked against the integrity hash npm publishes for the
package, and copied here so the hub never loads anything from the internet
(the page's Content-Security-Policy would forbid it anyway).

| Package | Version | Licence | Used for | Source and integrity |
| --- | --- | --- | --- | --- |
| katex | 0.19.1 | MIT | `vendor/katex/` (math), without its .woff and .ttf fallbacks | https://registry.npmjs.org/katex/-/katex-0.19.1.tgz<br>`sha512-jG8uKntjSEcm2EpQOh0XturpPuuC9r3Sq5HLHdsFdWZT27E672SF19QEi+of0/YeOy15lDgRhKvr5614uRrEfA==` |
| mermaid | 11.17.2 | MIT (bundles d3, dagre-d3-es, cytoscape, khroma, katex, chevrotain and lodash under MIT/ISC, and DOMPurify under Apache-2.0) | `vendor/mermaid/mermaid.min.js` (draws ```mermaid diagrams in the Read view; fetched only when a note has one). Version 11, not 12, because 12's single-file build also bundles the Eclipse Layout Kernel (EPL-2.0). Built here in `tools/mermaid` rather than copied from the package, so it carries DOMPurify 3.5.3: the package's own file has 3.4.12, an older one | https://registry.npmjs.org/mermaid/-/mermaid-11.17.2.tgz<br>npm integrity hashes of it and all it bundles are pinned in `tools/mermaid/package-lock.json`; rebuild with `cd tools/mermaid && npm ci --ignore-scripts && npm run build` |
| @fontsource/inter | 5.3.0 | OFL-1.1 | `fonts/inter-*` (Latin and Latin-ext, 400/500/600) | https://registry.npmjs.org/@fontsource/inter/-/inter-5.3.0.tgz<br>`sha512-RofMylZmjlJEfELXeNHFWBRcSs75rGU/6bV2S2jfnvv/3rPXPGe0LgUJTklcHZ9lM4OZmAVFhcJPnACfb91A3g==` |
| @fontsource/marcellus | 5.3.0 | OFL-1.1 | `fonts/marcellus-*` (400) | https://registry.npmjs.org/@fontsource/marcellus/-/marcellus-5.3.0.tgz<br>`sha512-cMnanjpiPIC7Rq4GXIA/Zal5WLSoDV5Mc681tMkWsWfKHXnRnLGlhuGeBnLF6HrqtFkiSdiuy4NCSPfOrz266w==` |
| @fontsource/caveat | latest (2026-12-15) | OFL-1.1 | `fonts/caveat-*` (600, Latin); also `apple/Styli/Resources/Fonts/Caveat-SemiBold.ttf`, `android/.../res/font/caveat_semibold.ttf`: the tour's hand-drawn chart | https://cdn.jsdelivr.net/fontsource/fonts/caveat@latest/ |
| @fontsource/jetbrains-mono | 5.3.0 | OFL-1.1 | `fonts/jetbrains-mono-*` (400) | https://registry.npmjs.org/@fontsource/jetbrains-mono/-/jetbrains-mono-5.3.0.tgz<br>`sha512-fqDfB5I9f1p1TV486aUgB9t8zP84P0O1FtQR5Ol9vjwPy+S+EIGlVYm1cvj2W5shcZMTg2nZFdVMoH5wFu8a1A==` |
| pdfjs-dist | 6.5.438 | Apache-2.0 | `vendor/pdfjs/pdf.min.mjs` and `pdf.worker.min.mjs` (a handwritten note made from an imported PDF: the original page is drawn under the ink; its standard-font, CMap and WebAssembly files are left out, so a PDF that uses a font it does not embed, or JPEG 2000 or JBIG2 pictures, is drawn with what the browser has or leaves them out) | https://registry.npmjs.org/pdfjs-dist/-/pdfjs-dist-6.5.438.tgz<br>`sha512-vg8Pw1x+AFKy4AMDvhuWl5cOYV8d698UoEANoFFhc79hqXDnZQqnOXoxw3HG907WHOg1JYOvLhP756boddFxpA==` |
| styli-editor.js | built from `tools/editor` | MIT (CodeMirror 6 packages and @replit/codemirror-vim 6.4.0, @codemirror/state 6.7.6, view 6.44.2, commands 6.11.2, lang-markdown 6.5.3, language 6.13.1, search 6.7.3, autocomplete 6.20.4, @lezer/highlight 1.2.5) | `vendor/editor/styli-editor.js`, the shared Markdown editor with vim keys, one minified ES module | npm integrity hashes are pinned in `tools/editor/package-lock.json`; rebuild with `cd tools/editor && npm ci && npm run build` |

Licence texts are in `licenses/`. The three font families are SIL OFL 1.1, KaTeX and
Mermaid are MIT and pdf.js is Apache 2.0.

## Updating

Fetch the new tarball from the URL pattern above, verify its `sha512` against
`https://registry.npmjs.org/<package>/<version>` (`dist.integrity`), unpack it
in an empty folder (never in the repo), copy the same files, and update this
table.
