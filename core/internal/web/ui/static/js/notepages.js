// Fetches the notes of a folder a page at a time, so the first page can be shown
// while the rest is still on its way.
// get(limit, offset) answers with an array of notes. first(notes) is offered the
// first page only, and says whether to carry on: false stops here with null.
export async function notePages(get, page, max, first) {
  const out = [];
  const seen = new Set();
  for (let offset = 0; offset < max; offset += page) {
    const notes = await get(page, offset);
    if (offset === 0 && notes.length === page && (await first(notes)) === false) return null;
    for (const n of notes) {
      if (seen.has(n.id)) continue; // the first one counts: a note can move between two answers
      seen.add(n.id);
      out.push(n);
    }
    if (notes.length < page) break;
  }
  return out;
}
