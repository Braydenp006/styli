// Unit tests for Audire in the page: the times and timestamp links (which must match the Go core's, so a link Mark
// writes is one the core reads), the filled-out part of a note, speakers' keys and the route. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";

globalThis.location = { protocol: "http:", host: "atrium.local", hash: "" }; // a browser, not the desktop window
const { stamp, markLink, timeLink, canRecordHere, lastWords } = await import("../ui/static/js/audire.js");
const { filledText, speakerKey, speakerLabel } = await import("../ui/static/js/views/audirenote.js");
const { writtenAs, orderKinds, startKind } = await import("../ui/static/js/writeitas.js");
const { parseRoute, href } = await import("../ui/static/js/router.js");

test("times read as minutes and seconds, with hours past an hour", () => {
  assert.equal(stamp(0), "0:00");
  assert.equal(stamp(761_900), "12:41");
  assert.equal(stamp(3_723_000), "1:02:03");
  assert.equal(stamp(-5), "0:00");
});

test("the recording bar shows the end of what was heard, cut at a word", () => {
  assert.equal(lastWords("  short  ", 90), "short");
  assert.equal(lastWords("one two three four", 10), "…three four");
  assert.equal(lastWords("abcdefghijklmnop", 5), "…lmnop");
});

test("Mark writes the link the core writes: the name escaped as a path, whole seconds", () => {
  assert.equal(markLink("Dec 13 14.02.opus", 761_900), "[12:41](Dec%2013%2014.02.opus#t=761)");
  assert.equal(markLink("Notes (2).opus", 5_000), "[0:05](Notes%20%282%29.opus#t=5)");
  assert.equal(markLink("Q&A @ 3+1=4.opus", 1_000), "[0:01](Q&A%20@%203+1=4.opus#t=1)");
});

test("a timestamp link is read back; other links are not", () => {
  assert.deepEqual(timeLink("Dec%2013%2014.02.opus#t=761"), { audio: "Dec 13 14.02.opus", seconds: 761 });
  assert.deepEqual(timeLink("./a.opus#t=1.5"), { audio: "a.opus", seconds: 1.5 });
  assert.equal(timeLink("https://example.com/a.opus#t=3"), null);
  assert.equal(timeLink("other/a.opus#t=3"), null);
  assert.equal(timeLink("a.opus"), null);
  assert.equal(timeLink("note.md"), null);
});

test("only the desktop window records", () => {
  assert.equal(canRecordHere(), false);
});

test("the filled-out part starts at its marker", () => {
  const text = "My notes\n\n<!-- styli:audire made=abc -->\n## Filled out from the recording\n- said [1:00](a.opus#t=60)\n";
  assert.equal(filledText(text), text.slice(text.indexOf("<!--")));
  assert.equal(filledText("Just notes"), "");
});

test("speakers are keyed as the note's speakers line keys them", () => {
  assert.equal(speakerKey("You"), "you");
  assert.equal(speakerKey("Person 3"), "3");
  assert.equal(speakerKey("Speaker 3"), "3");
  assert.equal(speakerLabel("Person 3"), "Speaker 3");
  assert.equal(speakerLabel("You"), "You");
  assert.equal(speakerKey("Dana"), "Dana");
});

test("the Audire tab has its own address", () => {
  assert.deepEqual(parseRoute("#/audire"), { name: "audire" });
  assert.deepEqual(parseRoute("#/audire/x"), { name: "notfound" });
  assert.equal(href.audire(), "#/audire");
});

test("actionItems extracts task items and Action items bullets without timestamp links", async () => {
  const { actionItems } = await import("../ui/static/js/views/audirenote.js");
  const filled = `<!-- styli:audire made=abc -->
## Filled out from the recording

### Discussion
- Reviewed Q1 numbers [01:12](call.opus#t=72)
- [ ] Send the deck to Dana [02:30](call.opus#t=150)

### Action items
- Book the room for Thursday [05:10](call.opus#t=310)
- [x] Already done
- Send the deck to Dana [05:45](call.opus#t=345)

### Also discussed
- Coffee machine needs descaling
`;
  assert.deepEqual(actionItems(filled), [
    "Send the deck to Dana",
    "Book the room for Thursday",
  ]);
});

test("a note says what it is written as, and nothing while it waits", () => {
  assert.equal(writtenAs(null), "");
  assert.equal(writtenAs({ plain: true, spoken: true, as: "Hours" }), "");
  assert.equal(writtenAs({ plain: false, spoken: true, as: "Hours" }), "Hours");
  assert.equal(writtenAs({ plain: false, spoken: false, as: "" }), "Meeting");
});

test("the recommended kind comes first, and the list given stays as it was", () => {
  const kinds = [{ name: "Meeting" }, { name: "Hours" }, { name: "Idea" }];
  assert.deepEqual(orderKinds(kinds, "Idea").map((k) => k.name), ["Idea", "Meeting", "Hours"]);
  assert.deepEqual(orderKinds(kinds, "Gone").map((k) => k.name), ["Meeting", "Hours", "Idea"]);
  assert.equal(kinds[0].name, "Meeting");
});

test("the picker starts on the recommended kind, or on Let Styli choose", () => {
  const kinds = [{ name: "Meeting" }, { name: "Hours" }];
  assert.equal(startKind(kinds, "Hours"), "Hours");
  assert.equal(startKind(kinds, ""), "");
  assert.equal(startKind(kinds, "Gone"), "");
});
