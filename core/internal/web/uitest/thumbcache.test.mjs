import { test } from "node:test";
import assert from "node:assert/strict";
import { thumbKey, getThumb, putThumb, clearThumbs } from "../ui/static/js/thumbcache.js";

test("thumbnail key follows the PDF's version and page", () => {
  assert.equal(thumbKey({ pdf_page: 3, source: 1, source_version: "abc" }), "abc#3");
  assert.notEqual(thumbKey({ pdf_page: 3, source_version: "abc" }), thumbKey({ pdf_page: 4, source_version: "abc" }));
  assert.notEqual(thumbKey({ pdf_page: 3, source_version: "abc" }), thumbKey({ pdf_page: 3, source_version: "abd" }));
  assert.equal(thumbKey({ pdf_page: 3, source: 1 }), ""); // an older atrium sends no version: never kept
  assert.equal(thumbKey({ pdf_page: 0, source_version: "abc" }), "");
  assert.equal(thumbKey(undefined), "");
});

test("without IndexedDB the cover is drawn as before", async () => {
  assert.equal(typeof indexedDB, "undefined");
  await putThumb("/api/notes/a", "abc#1", "data:image/png;base64,AAAA");
  assert.equal(await getThumb("/api/notes/a", "abc#1"), undefined);
  await clearThumbs();
});
