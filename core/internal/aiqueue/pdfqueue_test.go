package aiqueue

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink/inkpb"
	"styli/core/internal/inkdraw"
)

// pdfPageLog is a page of an imported PDF: page n of source.pdf behind it, at a row of the grid, with or without a stroke.
func pdfPageLog(t *testing.T, n uint32, row int32, stroke bool) string {
	t.Helper()
	var b bytes.Buffer
	rec := func(r *inkpb.Record) {
		if _, err := protodelim.MarshalTo(&b, r); err != nil {
			t.Fatal(err)
		}
	}
	ev := func(e *inkpb.Event) { rec(&inkpb.Record{Body: &inkpb.Record_Event{Event: e}}) }
	rec(&inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
	ev(&inkpb.Event{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{Width: 21000, Height: 29700, PdfPage: n, Row: row}}})
	if stroke {
		ev(&inkpb.Event{Device: "t", Seq: 2, Id: []byte("s"), Kind: &inkpb.Event_StrokeAdded{StrokeAdded: &inkpb.StrokeAdded{
			Color: 0xFF000000, Width: 100, X0: 100, Y0: 5000, Dx: []int32{3000}, Dy: []int32{0}}}})
	}
	return b.String()
}

func samplePDF(pages ...string) string {
	p := inkdraw.NewPDF()
	for _, text := range pages {
		p.BeginPage(0, 0, 1000, 1400, inkdraw.Color{})
		p.Text(100, 200, text, 20, inkdraw.Color{A: 255}, false, 0)
		p.EndPage()
	}
	return string(p.Bytes())
}

// A slides PDF: a page with no writing is its slide text with no reader call, a written one is the slide text and then
// the reading, and the note follows the grid order, not the file names.
func TestPDFNotebookIsRead(t *testing.T) {
	r := newRig(t, true)
	r.put("Deck.ink/source.pdf", samplePDF("Cell biology", "Mitosis"))
	r.put("Deck.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pdfPageLog(t, 1, 1, false))
	r.put("Deck.ink/page-002-bbbbbbbbbbbbbbbb.stylog", pdfPageLog(t, 2, 0, true))
	if got := r.count("pending"); got != 2 {
		t.Fatalf("pending %d, want 2 (a PDF notebook is no longer skipped)", got)
	}
	r.advance(time.Hour)
	for r.step() {
	}
	if c := r.calls.Load(); c != 1 {
		t.Fatalf("reader called %d times, want 1 (the page with no writing needs none)", c)
	}
	a, err := r.q.Assemble(r.noteID())
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Parts) != 2 || a.Pending != 0 {
		t.Fatalf("parts %d pending %d", len(a.Parts), a.Pending)
	}
	if p := a.Parts[0]; !strings.HasPrefix(p.Name, "page-002") || p.Text != "Mitosis\n\n# reading 1" {
		t.Fatalf("first part %q: %q", p.Name, p.Text)
	}
	if p := a.Parts[1]; p.Text != "Cell biology" {
		t.Fatalf("second part %q", p.Text)
	}
}

// "Don't convert" reads nothing and asks no one.
func TestPDFNotebookNone(t *testing.T) {
	r := newRig(t, true)
	h := r.set.Hub()
	h.AI.DefaultPDFProfile = "none"
	r.set.SetHub(h)
	r.put("Deck.ink/source.pdf", samplePDF("Cell biology"))
	r.put("Deck.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pdfPageLog(t, 1, 0, true))
	r.advance(time.Hour)
	for r.step() {
	}
	a, _ := r.q.Assemble(r.noteID())
	if r.calls.Load() != 0 || len(a.Parts) != 1 || a.Parts[0].Text != "" {
		t.Fatalf("calls %d parts %+v", r.calls.Load(), a.Parts)
	}
}

// PDF notebooks already in a vault when this version first runs are held, not read unasked.
func TestPDFNotebooksAlreadyThereAreHeld(t *testing.T) {
	r := newRig(t, true)
	if _, err := r.q.db.Exec(`DELETE FROM meta WHERE k='pdf_baseline'`); err != nil {
		t.Fatal(err)
	}
	// Both files are there before the first scan of this version, as after an update.
	os.MkdirAll(filepath.Join(r.root, "Deck.ink"), 0o755)
	os.WriteFile(filepath.Join(r.root, "Deck.ink/source.pdf"), []byte(samplePDF("Cell biology")), 0o644)
	at := time.Now().Add(-time.Hour) // settled, as put leaves its files
	os.Chtimes(filepath.Join(r.root, "Deck.ink/source.pdf"), at, at)
	r.put("Deck.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pdfPageLog(t, 1, 0, true))
	r.put("N.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pageLog(t, false, 1)) // a later scan: an ordinary notebook still waits
	if h, p := r.count("held"), r.count("pending"); h != 1 || p != 1 {
		t.Fatalf("held %d pending %d", h, p)
	}
}

// A PDF that cannot be read still has the writing read, and the feed says why once.
func TestPDFTextUnreadable(t *testing.T) {
	r := newRig(t, true)
	r.put("Deck.ink/source.pdf", "not a pdf")
	r.put("Deck.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pdfPageLog(t, 1, 0, true))
	r.put("Deck.ink/page-002-bbbbbbbbbbbbbbbb.stylog", pdfPageLog(t, 2, 1, true))
	r.advance(time.Hour)
	for r.step() {
	}
	if r.calls.Load() != 2 {
		t.Fatalf("calls %d", r.calls.Load())
	}
	n := 0
	for _, f := range r.feed {
		if strings.Contains(f, "PDF text of Deck is left out") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("feed %q", r.feed)
	}
}
