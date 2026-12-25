package syncdev

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
	"styli/core/internal/notecards"
	"styli/core/internal/vault"
)

// ---- real page logs ----

func inkRec(r *inkpb.Record) string {
	var b bytes.Buffer
	must(protodelim.MarshalTo(&b, r))
	return b.String()
}

// realPage is a page log with nothing on it.
func realPage() string {
	return inkRec(&inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: ink.Version}}})
}

// strokeAt is one stroke, by a writer only it has; two with the same y are in
// the same place.
func strokeAt(writer string, y int) string {
	return inkRec(&inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: writer, Seq: 1, Id: []byte(writer),
		Kind: &inkpb.Event_StrokeAdded{StrokeAdded: &inkpb.StrokeAdded{Tool: inkpb.Tool_TOOL_PEN, Width: 30, X0: 100, Y0: int32(y), Dx: []int32{50}, Dy: []int32{0}}}}}})
}

func copyOf(page, content string) string {
	return "Maths/N.ink/" + conflictName(page, hash([]byte(content)))
}

const (
	p1 = "Maths/N.ink/page-001.stylog"
	p2 = "Maths/N.ink/page-002.stylog"
)

var blank = realPage() + strokeAt("start", 0)

func realNotebook(w *world) {
	n := w.on(w.d1.v)
	n.put(p1, blank)
	n.put(p2, realPage()+strokeAt("second", 0))
	n.put("Maths/N.ink/note.json", `{"title":"N","kind":"ink","made":1}`)
	n.put("Maths/N.ink/cover.stylog", realPage())
	n.put("Maths/N.ink/pictures/aa.jpg", "a picture")
	n.put("Maths/N.ink/source.pdf", "a pdf")
}

const md = "Maths/N.ink/N.md"

func noted(w *world) {
	realNotebook(w)
	w.on(w.d1.v).put(md, "one\ntwo\nthree\nfour\nfive\n")
}

func (n nb) add(rel, more string) { n.t.Helper(); n.put(rel, n.read(rel)+more) }

// both makes one change on each device while apart. d1 syncs first unless the
// fault stops it, so either may be the one that merges.
func bothDo(a, b func(n nb)) func(w *world) {
	return func(w *world) { a(w.on(w.d1.v)); b(w.on(w.d2.v)) }
}

func onlyFiles(t *testing.T, f map[string]string, n int) {
	t.Helper()
	if len(f) != n {
		var names []string
		for p := range f {
			names = append(names, p)
		}
		t.Fatalf("%d files, want %d: %q", len(f), n, names)
	}
}

// oneCopy wants page to hold one of the two contents, and a copy beside it the other.
func oneCopy(t *testing.T, f map[string]string, page, x, y string) {
	t.Helper()
	name := filepath.Base(page)
	switch {
	case f[page] == x:
		has(t, f, copyOf(name, y), y)
	case f[page] == y:
		has(t, f, copyOf(name, x), x)
	default:
		t.Fatalf("%s is neither", page)
	}
}

var mergeScenarios = []scenario{
	{
		name:  "the same page, apart",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.add(p1, strokeAt("one", 2000)) },
			func(n nb) { n.add(p1, strokeAt("two", 4000)) }),
		want: func(t *testing.T, f map[string]string) {
			contains(t, f, p1, blank, strokeAt("one", 2000), strokeAt("two", 4000))
			if len(f[p1]) != len(blank)+len(strokeAt("one", 2000))+len(strokeAt("two", 4000)) {
				t.Fatal("something is there twice")
			}
			onlyFiles(t, f, 6)
		},
	},
	{
		name:  "the same page, the same place",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.add(p1, strokeAt("one", 2000)) },
			func(n nb) { n.add(p1, strokeAt("two", 2010)) }),
		want: func(t *testing.T, f map[string]string) {
			oneCopy(t, f, p1, blank+strokeAt("one", 2000), blank+strokeAt("two", 2010))
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "different pages, a new one each, and a move",
		setup: realNotebook,
		act: bothDo(func(n nb) {
			n.add(p1, strokeAt("one", 2000))
			n.put("Maths/N.ink/page-003-a.stylog", blank)
			must(0, n.v.Move(n.group("Maths/N.ink").ID, "Physics"))
		}, func(n nb) {
			n.add(p2, strokeAt("two", 2000))
			n.put("Maths/N.ink/page-003-b.stylog", blank)
		}),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, "Physics/N.ink/page-001.stylog", blank+strokeAt("one", 2000))
			contains(t, f, "Physics/N.ink/page-002.stylog", strokeAt("two", 2000))
			has(t, f, "Physics/N.ink/page-003-a.stylog", blank)
			has(t, f, "Physics/N.ink/page-003-b.stylog", blank)
			onlyFiles(t, f, 8)
		},
	},
	{
		name:  "a page deleted on one, written on the other",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.deletePage("Maths/N.ink", "page-001.stylog") },
			func(n nb) { n.add(p1, strokeAt("two", 2000)) }),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, p1, blank+strokeAt("two", 2000))
			has(t, f, copyOf("deleted-page-001.stylog", blank), blank)
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "a page written on and deleted on one, written on the other",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.add(p1, strokeAt("two", 2000)) },
			func(n nb) {
				n.add(p1, strokeAt("last", 3000))
				n.deletePage("Maths/N.ink", "page-001.stylog")
			}),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, p1, blank+strokeAt("two", 2000))
			onlyFiles(t, f, 7)
			// The deleting device's log goes into the copy if it is the one that
			// merges; if not, all the other side can know is what both had.
			with := blank + strokeAt("last", 3000)
			if f[copyOf("deleted-page-001.stylog", with)] != with && f[copyOf("deleted-page-001.stylog", blank)] != blank {
				t.Fatalf("no copy: %v", f)
			}
		},
	},
	{
		name:  "a page deleted on one, another page written on the other",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.deletePage("Maths/N.ink", "page-001.stylog") },
			func(n nb) { n.add(p2, strokeAt("two", 2000)) }),
		want: func(t *testing.T, f map[string]string) {
			lacks(t, f, p1)
			contains(t, f, p2, strokeAt("two", 2000))
			onlyFiles(t, f, 5)
		},
	},
	{
		name:  "each side deleted different pages: none is left",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.deletePage("Maths/N.ink", "page-001.stylog") },
			func(n nb) { n.deletePage("Maths/N.ink", "page-002.stylog") }),
		want: func(t *testing.T, f map[string]string) { onlyFiles(t, f, 4) },
	},
	{
		name:  "deleted on both, with more on one",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.deletePage("Maths/N.ink", "page-001.stylog") },
			func(n nb) {
				n.add(p1, strokeAt("two", 2000))
				n.deletePage("Maths/N.ink", "page-001.stylog")
			}),
		want: func(t *testing.T, f map[string]string) { lacks(t, f, p1); onlyFiles(t, f, 5) },
	},
	{
		name:  "the only file deleted on one, written on the other",
		setup: func(w *world) { w.on(w.d1.v).put(p1, blank) },
		act: bothDo(func(n nb) { n.deletePage("Maths/N.ink", "page-001.stylog") },
			func(n nb) { n.add(p1, strokeAt("two", 2000)) }),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, p1, blank+strokeAt("two", 2000))
			onlyFiles(t, f, 2)
		},
	},
	{
		name: "a page made in a notebook with no files left",
		setup: func(w *world) {
			n := w.on(w.d1.v)
			n.put(p1, blank)
			w.syncAll()
			n.deletePage("Maths/N.ink", "page-001.stylog")
		},
		act:  func(w *world) { w.on(w.d2.v).put(p2, blank) },
		want: func(t *testing.T, f map[string]string) { has(t, f, p2, blank); onlyFiles(t, f, 1) },
	},
	{
		name:  "note.json, different fields",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.put("Maths/N.ink/note.json", `{"title":"One","kind":"ink","made":1}`) },
			func(n nb) { n.put("Maths/N.ink/note.json", `{"title":"N","kind":"ink","new":[1, 2]}`) }),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, "Maths/N.ink/note.json", `{"kind":"ink","new":[1,2],"title":"One"}`)
			onlyFiles(t, f, 6)
		},
	},
	{
		name:  "note.json cannot be read",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.put("Maths/N.ink/note.json", `{"title":"One","kind":"ink","made":1}`) },
			func(n nb) { n.put("Maths/N.ink/note.json", `{"title":`) }),
		want: func(t *testing.T, f map[string]string) {
			onlyFiles(t, f, 7)
			all := fmt.Sprint(f)
			if !strings.Contains(all, `"One"`) || !strings.Contains(all, `{"title": `) && !strings.Contains(all, `{"title":]`) {
				t.Fatal(all)
			}
		},
	},
	{
		name:  "the cover, the PDF and a picture",
		setup: realNotebook,
		act: bothDo(func(n nb) {
			n.add("Maths/N.ink/cover.stylog", strokeAt("one", 0))
			n.put("Maths/N.ink/source.pdf", "pdf one")
			n.put("Maths/N.ink/pictures/aa.jpg", "picture one")
		}, func(n nb) {
			n.add("Maths/N.ink/cover.stylog", strokeAt("two", 9000))
			n.put("Maths/N.ink/source.pdf", "pdf two")
			n.put("Maths/N.ink/pictures/aa.jpg", "picture two")
		}),
		want: func(t *testing.T, f map[string]string) {
			oneCopy(t, f, "Maths/N.ink/cover.stylog", realPage()+strokeAt("one", 0), realPage()+strokeAt("two", 9000))
			all := fmt.Sprint(f)
			for _, s := range []string{"pdf one", "pdf two", "picture one", "picture two"} {
				if strings.Count(all, s) != 1 {
					t.Fatalf("%q is not there once: %v", s, f)
				}
			}
			onlyFiles(t, f, 9)
		},
	},
	{
		name: "a conflict settled on one, another page written on the other",
		setup: func(w *world) {
			realNotebook(w)
			w.syncAll()
			w.on(w.d1.v).add(p1, strokeAt("one", 2000))
			w.on(w.d2.v).add(p1, strokeAt("two", 2010))
			settle(w.t, w.a, w.devices()...)
		},
		act: func(w *world) {
			settleConflict(w.t, w.on(w.d1.v))
			w.on(w.d2.v).add(p2, strokeAt("three", 2000))
		},
		want: func(t *testing.T, f map[string]string) {
			has(t, f, p1, blank+strokeAt("one", 2000))
			contains(t, f, p2, strokeAt("three", 2000))
			onlyFiles(t, f, 6)
		},
	},
	{
		name:  "the Markdown, different lines",
		setup: noted,
		act: bothDo(func(n nb) { n.put(md, "ONE\ntwo\nthree\nfour\nfive\n") },
			func(n nb) { n.put(md, "one\ntwo\nthree\nfour\nFIVE\n") }),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, md, "ONE\ntwo\nthree\nfour\nFIVE\n")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the Markdown, the same line",
		setup: noted,
		act: bothDo(func(n nb) { n.put(md, "ONE\ntwo\nthree\nfour\nfive\n") },
			func(n nb) { n.put(md, "UNO\ntwo\nthree\nfour\nfive\n") }),
		want: func(t *testing.T, f map[string]string) {
			contains(t, f, md, "ONE", "UNO", "<<<<<<< this device")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the Markdown on one, ink on the other",
		setup: noted,
		act: bothDo(func(n nb) { n.put(md, "new text\n") },
			func(n nb) { n.add(p1, strokeAt("two", 2000)) }),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, md, "new text\n")
			has(t, f, p1, blank+strokeAt("two", 2000))
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the notebook renamed by hand on one, its Markdown edited on the other",
		setup: noted,
		act: bothDo(func(n nb) {
			must(0, os.Rename(n.path("Maths/N.ink"), n.path("Maths/M.ink")))
			n.scan()
		}, func(n nb) { n.put(md, "new text\n") }),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, "Maths/M.ink/M.md", "new text\n")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "renamed and its Markdown edited on one, edited on the other",
		setup: noted,
		act: bothDo(func(n nb) {
			must(0, os.Rename(n.path("Maths/N.ink"), n.path("Maths/M.ink")))
			n.put("Maths/M.ink/N.md", "ONE\ntwo\nthree\nfour\nfive\n")
		}, func(n nb) { n.put(md, "one\ntwo\nthree\nfour\nFIVE\n") }),
		want: func(t *testing.T, f map[string]string) {
			has(t, f, "Maths/M.ink/M.md", "ONE\ntwo\nthree\nfour\nFIVE\n")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the Markdown made on both",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.put(md, "from one\n") },
			func(n nb) { n.put(md, "from two\n") }),
		want: func(t *testing.T, f map[string]string) {
			contains(t, f, md, "from one", "from two")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the cards, a different card added on each",
		setup: carded,
		act: bothDo(func(n nb) { n.put(cards, cardsOf("A", "first", "B", "from one")) },
			func(n nb) { n.put(cards, cardsOf("A", "first", "C", "from two")) }),
		want: func(t *testing.T, f map[string]string) {
			contains(t, f, cards, "styli:card=A ", "styli:card=B ", "styli:card=C ", "from one", "from two")
			lacksText(t, f, cards, "<<<<<<<", "clash=")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the cards, the same card changed on both",
		setup: carded,
		act: bothDo(func(n nb) { n.put(cards, cardsOf("A", "changed on one")) },
			func(n nb) { n.put(cards, cardsOf("A", "changed on two")) }),
		want: func(t *testing.T, f map[string]string) {
			contains(t, f, cards, "changed on one", "changed on two", "clash=1")
			lacksText(t, f, cards, "<<<<<<<")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the cards, one removed on one and another changed on the other",
		setup: carded2,
		act: bothDo(func(n nb) { n.put(cards, cardsFile) },
			func(n nb) { n.put(cards, cardsOf("A", "first", "Z", "changed")) }),
		want: func(t *testing.T, f map[string]string) {
			contains(t, f, cards, "styli:card=A ", "changed")
			lacksText(t, f, cards, "styli:card=Z -->\n  last", "<<<<<<<")
			onlyFiles(t, f, 7)
		},
	},
	{
		name:  "the cards made on both",
		setup: realNotebook,
		act: bothDo(func(n nb) { n.put(cards, cardsOf("B", "from one")) },
			func(n nb) { n.put(cards, cardsOf("C", "from two")) }),
		want: func(t *testing.T, f map[string]string) {
			contains(t, f, cards, "from one", "from two")
			lacksText(t, f, cards, "<<<<<<<")
			onlyFiles(t, f, 7)
		},
	},
}

// A notebook's cards (notecards.NotebookFile), merged card by card.
const cards = "Maths/N.ink/" + notecards.NotebookFile

// cardsOf is a cards file of sticky cards, given as id, text, id, text...
func cardsOf(idText ...string) string {
	var cs []string
	for i := 0; i < len(idText); i += 2 {
		cs = append(cs, "- sticky <!-- styli:card="+idText[i]+" -->\n  "+idText[i+1])
	}
	return notecards.Marker + "\n" + strings.Join(cs, "\n\n")
}

var cardsFile = cardsOf("A", "first")

// lacksText fails if the file p holds any of nots.
func lacksText(t *testing.T, files map[string]string, p string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(files[p], n) {
			t.Fatalf("%s holds %q:\n%s", p, n, files[p])
		}
	}
}

func carded(w *world) {
	realNotebook(w)
	w.on(w.d1.v).put(cards, cardsFile)
}

func carded2(w *world) {
	realNotebook(w)
	w.on(w.d1.v).put(cards, cardsOf("A", "first", "Z", "last"))
}

// settleConflict is what the app does when a person has chosen: the copies are
// deleted as pages are, then the flag is cleared.
func settleConflict(t *testing.T, n nb) {
	t.Helper()
	g := n.group("Maths/N.ink")
	if err := n.v.SetConflict(g.ID, false); !errors.Is(err, vault.ErrContested) {
		t.Fatal("settled with copies left:", err)
	}
	for _, f := range g.Files {
		if strings.HasPrefix(g.Name(f), vault.ConflictPrefix) {
			n.deletePage("Maths/N.ink", g.Name(f))
		}
	}
	must(0, n.v.SetConflict(g.ID, false))
}

func TestInkMergeDroppedRequestsAndLostReplies(t *testing.T) {
	withNotebooks(t)
	for _, sc := range mergeScenarios {
		t.Run(sc.name, func(t *testing.T) {
			for target := 0; target < 2; target++ {
				n := sc.run(t, target, dropRequest, 0)
				for _, kind := range []faultKind{dropRequest, dropReply, cutReply} {
					for _, k := range points(n) {
						t.Run(fmt.Sprintf("device %d, %s, request %d of %d", target+1, kind, k, n), func(t *testing.T) {
							sc.run(t, target, kind, k)
						})
					}
				}
			}
		})
	}
}

func TestInkMergeCrashBeforeEveryWrite(t *testing.T) {
	withNotebooks(t)
	for _, sc := range mergeScenarios {
		t.Run(sc.name, func(t *testing.T) {
			for target := 0; target < 2; target++ {
				n := sc.run(t, target, crash, 0)
				for _, k := range points(n) {
					t.Run(fmt.Sprintf("device %d, crash before write %d of %d", target+1, k, n), func(t *testing.T) {
						sc.run(t, target, crash, k)
					})
				}
			}
		})
	}
}

// ---- what is kept, and what is flagged ----

// The device's log from before a merge is a saved version, even with history off.
func TestInkMergeKeepsTheOldLog(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	w.historyOff()
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d1.v).add(p1, strokeAt("one", 2000))
	w.on(w.d2.v).add(p1, strokeAt("two", 4000))
	mine := w.on(w.d2.v).read(p1)
	settle(t, w.a, w.devices()...)
	found := false
	id := w.on(w.d2.v).group("Maths/N.ink").ID
	for _, gz := range must(filepath.Glob(filepath.Join(w.d2.root, ".ids", "history", id, "*", "*.gz"))) {
		zr := must(gzip.NewReader(bytes.NewReader(must(os.ReadFile(gz)))))
		found = found || string(must(io.ReadAll(zr))) == mine
	}
	if !found {
		t.Fatal("the log before the merge was not saved")
	}
	for _, v := range w.vaults() {
		if w.on(v).group("Maths/N.ink").Conflict {
			t.Fatal("a clean merge was flagged")
		}
	}
}

func TestInkConflictIsFlaggedUntilSettled(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	var told []string
	w.a.v.SetObserver(func(kind, text string) { told = append(told, kind+": "+text) })
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d1.v).add(p1, strokeAt("one", 2000))
	w.on(w.d2.v).add(p1, strokeAt("two", 2010))
	settle(t, w.a, w.devices()...)
	id := w.on(w.d1.v).group("Maths/N.ink").ID
	flagOn(t, id, w.vaults()...)
	if w.on(w.a.v).read(p1) != blank+strokeAt("one", 2000) {
		t.Fatal("the page does not show the atrium's version")
	}
	if len(told) != 1 || !strings.Contains(told[0], "conflict: “N”") {
		t.Fatalf("%q", told)
	}
	// The page can still be written on meanwhile.
	w.on(w.d2.v).add(p1, strokeAt("three", 6000))
	settle(t, w.a, w.devices()...)
	flagOn(t, id, w.vaults()...)
	settleConflict(t, w.on(w.d2.v))
	settle(t, w.a, w.devices()...)
	for _, v := range w.vaults() {
		g := w.on(v).group("Maths/N.ink")
		if g.Conflict || g.Contested() || len(g.Gone) != 1 {
			t.Fatalf("%+v", g)
		}
		name := filepath.Base(copyOf("page-001.stylog", blank+strokeAt("two", 2010)))
		if w.on(v).read("Maths/N.ink/.deleted/"+name) != blank+strokeAt("two", 2010) {
			t.Fatal("the version not kept is gone")
		}
	}
}

// Clearing the flag on one device does not clear it for a conflict that device
// had not seen.
func TestInkFlagStaysForAnotherConflict(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d1.v).add(p1, strokeAt("one", 2000))
	w.on(w.d2.v).add(p1, strokeAt("two", 2010))
	settle(t, w.a, w.devices()...)
	settleConflict(t, w.on(w.d1.v)) // offline
	d3 := w.a.deviceWith(t, nil)
	d3.sync(t)
	w.on(d3.v).add(p2, strokeAt("a", 2000))
	w.on(w.d2.v).add(p2, strokeAt("b", 2010))
	for i := 0; i < 2; i++ { // both, not d1
		w.d2.sync(t)
		d3.sync(t)
	}
	settle(t, w.a, w.d1, w.d2, d3)
	for _, v := range append(w.vaults(), d3.v) {
		g := w.on(v).group("Maths/N.ink")
		if !g.Conflict || !g.Contested() || len(g.Gone) != 1 {
			t.Fatalf("%+v", g)
		}
	}
}

// A copy already settled comes back if the same conflict does.
func TestInkSettledConflictAgain(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	two := blank + strokeAt("two", 2010)
	d3 := w.a.deviceWith(t, nil)
	d3.sync(t)
	w.on(w.d1.v).add(p1, strokeAt("one", 2000))
	w.on(w.d2.v).put(p1, two)
	w.on(d3.v).put(p1, two) // the same strokes, carried there some other way
	settle(t, w.a, w.devices()...)
	settleConflict(t, w.on(w.d1.v))
	settle(t, w.a, w.devices()...)
	settle(t, w.a, w.d1, w.d2, d3)
	f := tree(t, w.a.v.Root())
	has(t, f, copyOf("page-001.stylog", two), two)
	has(t, f, p1, blank+strokeAt("one", 2000))
	flagOn(t, w.on(w.a.v).group("Maths/N.ink").ID, w.vaults()...)
}

// A conflict copy someone wrote on keeps what was written, though the merge
// that made it is done again.
func TestInkConflictCopyWrittenOn(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d1.v).add(p1, strokeAt("one", 2000))
	two := blank + strokeAt("two", 2010)
	w.on(w.d2.v).put(p1, two)
	w.d1.sync(t)
	c := copyOf("page-001.stylog", two)
	id := w.on(w.d2.v).group("Maths/N.ink").ID
	base, local, remote := must(w.d2.e.rec.base(id)), must(w.d2.v.Get(id)), must(w.a.v.Get(id))
	must(0, w.d2.e.mergeNotebook(context.Background(), id, base, local, remote))
	w.on(w.d2.v).add(c, strokeAt("more", 8000))
	w.on(w.d2.v).put(p1, two) // and the page as it was
	must(0, w.d2.e.mergeNotebook(context.Background(), id, base, must(w.d2.v.Get(id)), remote))
	if got := w.on(w.d2.v).read(c); got != two+strokeAt("more", 8000) {
		t.Fatalf("%q", got)
	}
	settle(t, w.a, w.devices()...)
}

// A cover taken off on one device and drawn on on the other.
func TestInkCoverTakenOffAndDrawnOn(t *testing.T) {
	withNotebooks(t)
	for _, first := range []int{0, 1} {
		w := newWorld(t)
		realNotebook(w)
		settle(t, w.a, w.devices()...)
		n := w.on(w.d1.v)
		must(0, os.MkdirAll(n.path("Maths/N.ink/.deleted"), 0o755))
		must(0, os.Rename(n.path("Maths/N.ink/cover.stylog"), n.path("Maths/N.ink/.deleted/cover-123.stylog")))
		n.scan()
		w.on(w.d2.v).add("Maths/N.ink/cover.stylog", strokeAt("two", 0))
		w.devices()[first].sync(t)
		settle(t, w.a, w.devices()...)
		f := tree(t, w.a.v.Root())
		has(t, f, "Maths/N.ink/cover.stylog", realPage()+strokeAt("two", 0))
		has(t, f, copyOf("deleted-cover.stylog", realPage()), realPage())
	}
}

// An old log reconnecting: a device comes back with strokes from long ago, when
// the page has been merged and written on many times since.
func TestInkOldLogReconnects(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	old := w.a.deviceWith(t, nil)
	old.sync(t)
	w.on(old.v).add(p1, strokeAt("old", 20000))
	for i := 1; i <= 5; i++ {
		w.on(w.d1.v).add(p1, strokeAt(fmt.Sprint("one", i), i*2000))
		w.on(w.d2.v).add(p1, strokeAt(fmt.Sprint("two", i), i*2000+1000))
		settle(t, w.a, w.devices()...)
	}
	settle(t, w.a, w.d1, w.d2, old)
	f := tree(t, w.a.v.Root())
	onlyFiles(t, f, 6)
	contains(t, f, p1, strokeAt("old", 20000), strokeAt("one5", 10000), strokeAt("two1", 3000))
	if l := must(ink.Parse(strings.NewReader(f[p1]))); len(l.Events) != 12 {
		t.Fatalf("%d events", len(l.Events))
	}
}

// A log that ended in a cut-off record when it synced has no base to be found
// once that is trimmed: the page is a conflict, with nothing lost.
func TestInkCutRecordTrimmed(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	w.on(w.d1.v).put(p1, blank+"\x7fcut")
	settle(t, w.a, w.devices()...)
	one, two := blank+strokeAt("one", 2000), blank+strokeAt("two", 4000)
	w.on(w.d1.v).put(p1, one)
	w.on(w.d2.v).put(p1, two)
	settle(t, w.a, w.devices()...)
	oneCopy(t, tree(t, w.a.v.Root()), p1, one, two)
}

// A page that is missing here cannot be merged: it waits, and nothing is taken
// for deleted. So does one changed since the scan.
func TestInkMergeWaits(t *testing.T) {
	withNotebooks(t)
	for _, how := range []string{"missing", "changed since"} {
		w := newWorld(t)
		realNotebook(w)
		settle(t, w.a, w.devices()...)
		w.on(w.d1.v).add(p1, strokeAt("one", 2000))
		w.d1.sync(t)
		n := w.on(w.d2.v)
		n.add(p1, strokeAt("two", 4000))
		kept := n.read(p1)
		if how == "missing" {
			must(0, os.Rename(n.path(p1), n.path("aside")))
		} else {
			kept += strokeAt("later", 6000)
			must(0, os.WriteFile(n.path(p1), []byte(kept), 0o644))
		}
		if s := w.d2.sync(t); len(s.Waiting) != 1 {
			t.Fatalf("%s: %+v", how, s)
		}
		if how == "missing" {
			must(0, os.Rename(n.path("aside"), n.path(p1)))
		} else if n.read(p1) != kept {
			t.Fatal("written over")
		}
		n.scan()
		settle(t, w.a, w.devices()...)
		contains(t, tree(t, w.a.v.Root()), p1, strokeAt("one", 2000), strokeAt("two", 4000))
	}
}

// Damaged, newer and strange logs are never merged and never lost.
func TestInkUnreadableIsAConflict(t *testing.T) {
	withNotebooks(t)
	for _, bad := range []string{"\x03\xff\xff\xff", inkLog("not a record"), inkRec(&inkpb.Record{})} {
		w := newWorld(t)
		realNotebook(w)
		settle(t, w.a, w.devices()...)
		one, two := blank+strokeAt("one", 2000), blank+bad
		w.on(w.d1.v).put(p1, one)
		w.on(w.d2.v).put(p1, two)
		settle(t, w.a, w.devices()...)
		oneCopy(t, tree(t, w.a.v.Root()), p1, one, two)
	}
}

// A device restores an older copy, without a page the atrium has or had.
func TestInkOlderCopyRestored(t *testing.T) {
	withNotebooks(t)
	for _, there := range []string{"live", "trashed"} {
		t.Run(there, func(t *testing.T) {
			w := newWorld(t)
			realNotebook(w)
			settle(t, w.a, w.devices()...)
			id := w.on(w.d1.v).group("Maths/N.ink").ID
			w.on(w.d1.v).put("Maths/N.ink/page-003.stylog", blank)
			w.d1.sync(t)
			must(0, w.d2.e.rec.removeBase(id)) // its base is lost, then it trashes what it has
			must(0, w.d2.v.Trash(id))
			w.d2.sync(t)
			must(0, w.d2.v.Restore(id, ""))
			if there == "live" {
				must(0, w.a.v.Restore(id, ""))
			}
			settle(t, w.a, w.devices()...)
			f := tree(t, w.a.v.Root())
			has(t, f, "Maths/N.ink/page-003.stylog", blank)
			onlyFiles(t, f, 7)
		})
	}
}

// And the other way: the device's copy has a page the atrium never had.
func TestInkNewerCopyKeptAsCandidate(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	id := w.on(w.d1.v).group("Maths/N.ink").ID
	must(0, w.a.v.Trash(id))
	w.on(w.d2.v).put("Maths/N.ink/page-003.stylog", blank)
	w.d2.sync(t) // kept on the atrium as a candidate
	must(0, w.a.v.Restore(id, ""))
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.a.v.Root()), "Maths/N.ink/page-003.stylog", blank)
}

// A device that pulls a notebook with no files left has its folder all the same.
func TestInkNotebookWithNoFilesMoves(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	n := w.on(w.d1.v)
	n.put(p1, blank)
	n.deletePage("Maths/N.ink", "page-001.stylog")
	settle(t, w.a, w.devices()...)
	must(0, w.a.v.Move(n.group("Maths/N.ink").ID, "Physics"))
	settle(t, w.a, w.devices()...)
	for _, v := range w.vaults() {
		w.on(v).group("Physics/N.ink")
	}
}

// Two devices that both had the notebook before they synced, one with more.
func TestInkNeverAgreed(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	w.d1.sync(t)
	w.d2.sync(t)
	id := w.on(w.d1.v).group("Maths/N.ink").ID
	must(0, w.d2.e.rec.removeBase(id))
	w.on(w.d2.v).add(p1, strokeAt("two", 2000)) // the longer log has the shorter in it
	w.on(w.d1.v).add(p2, strokeAt("one", 2000))
	w.on(w.d1.v).put("Maths/N.ink/page-003.stylog", realPage())
	w.d1.sync(t)
	must(0, w.d2.v.Move(id, "Elsewhere")) // the atrium's folder wins
	settle(t, w.a, w.devices()...)
	f := tree(t, w.a.v.Root())
	has(t, f, p1, blank+strokeAt("two", 2000))
	contains(t, f, p2, strokeAt("one", 2000))
	has(t, f, "Maths/N.ink/page-003.stylog", realPage())
	onlyFiles(t, f, 7)
}

// The atrium restored from a backup: a page written on since is only longer, so
// it simply goes up again; one the backup's atrium was written on too is kept twice.
func TestInkRestoredBackup(t *testing.T) {
	withNotebooks(t)
	for name, apart := range map[string]bool{"written on since": false, "on the restored atrium too": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.historyOff()
			realNotebook(w)
			settle(t, w.a, w.devices()...)
			dir := w.a.backup(t)
			w.on(w.d1.v).add(p1, strokeAt("since", 2000))
			w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
			settle(t, w.a, w.devices()...)
			w.restoreFrom(dir, true)
			w.historyOff()
			if apart {
				w.on(w.a.v).add(p1, strokeAt("there", 2010))
			}
			settle(t, w.a, w.devices()...)
			f := tree(t, w.a.v.Root())
			second := realPage() + strokeAt("second", 0)
			has(t, f, p2, second) // the backup brings a deleted page back, as a conflict
			has(t, f, copyOf("deleted-page-002.stylog", second), second)
			if apart {
				oneCopy(t, f, p1, blank+strokeAt("since", 2000), blank+strokeAt("there", 2010))
				onlyFiles(t, f, 8)
			} else {
				has(t, f, p1, blank+strokeAt("since", 2000))
				onlyFiles(t, f, 7)
			}
		})
	}
}

// 300 pages and a 200 MB PDF: a merge moves and reads only what changed.
func TestInkMergeOfALargeNotebook(t *testing.T) {
	if testing.Short() {
		t.Skip("200 MB")
	}
	withNotebooks(t)
	w := newWorld(t)
	n := w.on(w.d1.v)
	must(0, os.MkdirAll(n.path("Big.ink"), 0o755))
	pdf := bytes.Repeat([]byte("0123456789abcdef"), 200<<20/16)
	must(0, os.WriteFile(n.path("Big.ink/source.pdf"), pdf, 0o644))
	for i := 0; i < 300; i++ {
		must(0, os.WriteFile(n.path(fmt.Sprintf("Big.ink/page-%03d.stylog", i)), []byte(blank), 0o644))
	}
	start := time.Now()
	n.scan()
	limit := max(5*time.Second, 2*time.Since(start)) // a slow machine takes long to read the PDF once, too
	w.syncAll()
	w.on(w.d1.v).add("Big.ink/page-007.stylog", strokeAt("one", 2000))
	w.on(w.d2.v).add("Big.ink/page-007.stylog", strokeAt("two", 4000))
	w.on(w.d2.v).add("Big.ink/page-008.stylog", strokeAt("two", 4000))
	w.d1.sync(t)
	w.d2.net.reset()
	start = time.Now()
	noWaiting(t, w.d2.sync(t))
	if n := w.d2.net.requests(); n > 10 || time.Since(start) > limit {
		t.Fatalf("%d requests in %s", n, time.Since(start))
	}
	t.Logf("merged in %s with %d requests", time.Since(start), w.d2.net.requests())
	contains(t, tree(t, w.a.v.Root()), "Big.ink/page-007.stylog", strokeAt("one", 2000), strokeAt("two", 4000))
}

// The log that was deleted is in the copy, strokes made just before deleting it
// too, if this device still has it; if not, what both sides had is.
func TestInkDeletedLogInTheCopy(t *testing.T) {
	withNotebooks(t)
	for _, still := range []bool{true, false} {
		w := newWorld(t)
		realNotebook(w)
		settle(t, w.a, w.devices()...)
		w.on(w.d1.v).add(p1, strokeAt("one", 2000))
		w.d1.sync(t)
		n := w.on(w.d2.v)
		n.add(p1, strokeAt("last", 3000))
		want := n.read(p1)
		n.deletePage("Maths/N.ink", "page-001.stylog")
		n.put("Maths/N.ink/.deleted/page-001.stylog.1", "some other log")
		if !still {
			must(0, os.Remove(n.path("Maths/N.ink/.deleted/page-001.stylog")))
			want = blank
		}
		settle(t, w.a, w.devices()...)
		f := tree(t, w.a.v.Root())
		has(t, f, copyOf("deleted-page-001.stylog", want), want)
		has(t, f, p1, blank+strokeAt("one", 2000))
	}
}

func TestInkOneSidedFields(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d1.v).put("Maths/N.ink/note.json", `{"title":"Atrium","kind":"ink","made":1}`)
	w.on(w.d2.v).put("Maths/N.ink/note.json", `{"title":"Device","kind":"pdf","made":1}`)
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.a.v.Root()), "Maths/N.ink/note.json", `{"kind":"pdf","made":1,"title":"Atrium"}`)
}

// A PDF kept twice flags the notebook, though there is no page to settle, and
// the copy is still a PDF.
func TestInkPDFClashIsFlagged(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d1.v).put("Maths/N.ink/source.pdf", "one")
	w.on(w.d2.v).put("Maths/N.ink/source.pdf", "two")
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.a.v.Root()), "Maths/N.ink/source-conflict-"+hash([]byte("two"))[:16]+".pdf", "two")
	id := w.on(w.a.v).group("Maths/N.ink").ID
	flagOn(t, id, w.vaults()...)
	must(0, w.d1.v.SetConflict(id, false)) // nothing is left to choose
}

func TestStartOf(t *testing.T) {
	a, b := inkLog("header"), inkLog("header", "stroke")
	for _, c := range []struct {
		log, ver string
		start    string
		ok       bool
	}{
		{b, a, a, true}, {b, b, b, true}, {a, b, "", false},
		{b + "\x7fcut", b, b, true},
		{b + "\x7fcut", b + "\x7fcut", b + "\x7fcut", true},
		{b + "\x7fcut", "other", "", false}, {b + "\xff\xff", "other", "", false}, {"", "x", "", false},
		{b + "\xff\xff\xff\xff\xff\xff\xff\xff\xff\x01", "other", "", false}, // a length that overflows
	} {
		got, ok := startOf([]byte(c.log), hash([]byte(c.ver)))
		if ok != c.ok || ok && string(got) != c.start {
			t.Fatalf("%q in %q: %q %v", c.ver, c.log, got, ok)
		}
	}
}

// The base is this copy, yet the atrium lacks one of its pages.
func TestInkPullNeverDropsAPage(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d2.v).put("Maths/N.ink/page-003.stylog", blank)
	g := w.on(w.d2.v).group("Maths/N.ink")
	must(0, w.d2.e.rec.saveBase(g.ID, w.d2.e.baseOf(g, nil)))
	w.on(w.d1.v).add(p1, strokeAt("one", 2000))
	settle(t, w.a, w.devices()...)
	f := tree(t, w.a.v.Root())
	has(t, f, "Maths/N.ink/page-003.stylog", blank)
	contains(t, f, p1, strokeAt("one", 2000))
}

// The base's note.json is the agreed one, never one changed since.
func TestInkNoteTextIsTheAgreedOne(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	n := w.on(w.d1.v)
	g := n.group("Maths/N.ink")
	if string(w.d1.e.noteText(g)) != n.read("Maths/N.ink/note.json") {
		t.Fatal("not read")
	}
	must(0, os.WriteFile(n.path("Maths/N.ink/note.json"), []byte(`{"title":"later"}`), 0o644))
	if got := w.d1.e.noteText(g); got != nil {
		t.Fatalf("%s", got)
	}
}

// A deleted page that comes back is told of once, as a zombie file; an ordinary
// clash is not one.
func TestInkZombieIsToldOf(t *testing.T) {
	withNotebooks(t)
	for _, zombie := range []bool{true, false} {
		w := newWorld(t)
		realNotebook(w)
		settle(t, w.a, w.devices()...)
		told := 0
		w.a.v.SetObserver(func(kind, text string) {
			if kind == "zombie" && strings.Contains(text, "“N”") {
				told++
			}
		})
		w.on(w.d1.v).add(p1, strokeAt("one", 2000))
		w.d1.sync(t)
		if zombie {
			w.on(w.d2.v).deletePage("Maths/N.ink", "page-001.stylog")
		} else {
			w.on(w.d2.v).add(p1, strokeAt("two", 2010))
		}
		settle(t, w.a, w.devices()...)
		w.on(w.d1.v).add(p2, strokeAt("later", 2000))
		settle(t, w.a, w.devices()...)
		if (told == 1) != zombie || told > 1 {
			t.Fatalf("zombie %v, told %d times", zombie, told)
		}
	}
}

// Without the text both sides had, nothing of either is dropped and it is flagged
// until no marker is left.
func TestInkNoteWithoutItsBase(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	noted(w)
	settle(t, w.a, w.devices()...)
	a, b := w.on(w.d1.v), w.on(w.d2.v)
	id := a.group("Maths/N.ink").ID
	base := must(w.d2.e.rec.base(id))
	if string(base.NoteText) != a.read(md) {
		t.Fatalf("the base has %q", base.NoteText)
	}
	base.NoteText = []byte("damaged")
	must(0, w.d2.e.rec.saveBase(id, *base))
	a.put(md, "from one\n")
	w.d1.sync(t)
	b.put(md, "from two\n")
	settle(t, w.a, w.devices()...)
	got := a.read(md)
	if !strings.Contains(got, "from one") || !strings.Contains(got, "from two") || !a.group("Maths/N.ink").Conflict {
		t.Fatalf("%q", got)
	}
	if err := a.v.SetConflict(id, false); !errors.Is(err, vault.ErrContested) {
		t.Fatal("cleared with markers left:", err)
	}
	a.put(md, "from one and two\n")
	must(0, a.v.SetConflict(id, false))
	settle(t, w.a, w.devices()...)
	if b.read(md) != "from one and two\n" || b.group("Maths/N.ink").Conflict {
		t.Fatal("not settled on the other device")
	}
}

// A delete everywhere never takes an edit made meanwhile with it.
func TestInkNoteDeletedAndEdited(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	noted(w)
	settle(t, w.a, w.devices()...)
	a, b := w.on(w.d1.v), w.on(w.d2.v)
	b.put(md, "edited while away\n")
	must(0, a.v.Trash(a.group("Maths/N.ink").ID))
	settle(t, w.a, w.devices()...)
	for _, c := range must(w.a.v.ListCandidates()) {
		for _, f := range c.Group.Files {
			if c.Group.Name(f) == vault.NoteMD && f.Version == hash([]byte("edited while away\n")) {
				return
			}
		}
	}
	t.Fatal("the edit is in no candidate")
}
