package aiqueue

import (
	"strings"
	"testing"
	"time"
)

const (
	p1 = "N.ink/page-001-aaaaaaaaaaaaaaaa.stylog"
	p2 = "N.ink/page-002-bbbbbbbbbbbbbbbb.stylog"
	p3 = "N.ink/page-003-cccccccccccccccc.stylog"
)

func TestAssembleKeepsPagesInOrderWithMarkers(t *testing.T) {
	r := newRig(t, true)
	r.put(p1, pageLog(t, false, 2000))
	r.put(p2, pageLogW(t, false, 2000, 29700, 21000)) // a landscape sheet
	r.put(p3, pageLog(t, true, 0))                    // blank: only its marker
	r.advance(20 * time.Minute)
	for range 3 {
		r.step()
	}
	got, err := r.q.Assemble(r.noteID())
	if err != nil {
		t.Fatal(err)
	}
	want := "<!-- styli:page 1 portrait -->\n\n# reading 1\n\n<!-- styli:page 2 landscape -->\n\n# reading 2\n\n<!-- styli:page 3 portrait -->\n\n"
	if got.Markdown() != want || got.Pending != 0 || got.Failed != 0 {
		t.Fatalf("%+v\nwant %q", got, want)
	}

	// A page edited since keeps its earlier text, and the note says it is not final.
	r.advance(time.Minute)
	r.put(p2, pageLogW(t, false, 5000, 29700, 21000))
	got, _ = r.q.Assemble(r.noteID())
	if got.Pending != 1 || !strings.Contains(got.Markdown(), "# reading 2") {
		t.Fatalf("%+v", got)
	}
}

func TestAssembleFailedPages(t *testing.T) {
	r := newRig(t, true)
	r.code.Store(500)
	r.put(p1, pageLog(t, false, 2000))
	r.advance(20 * time.Minute)
	for range 4 { // four failures, with the waits between them
		r.step()
		r.advance(30 * time.Minute)
	}
	got, _ := r.q.Assemble(r.noteID())
	if got.Failed != 1 || !strings.Contains(got.Markdown(), "[PAGE 1 FAILED:") {
		t.Fatalf("%+v", got)
	}

	// A page that failed after it had output keeps the old output instead.
	r.code.Store(0)
	r.q.ConvertNow(r.noteID())
	r.step()
	r.advance(time.Minute)
	r.put(p1, pageLog(t, false, 6000))
	r.code.Store(500)
	r.advance(20 * time.Minute)
	for range 4 {
		r.step()
		r.advance(30 * time.Minute)
	}
	got, _ = r.q.Assemble(r.noteID())
	if got.Failed != 0 || !strings.Contains(got.Markdown(), "# reading") || strings.Contains(got.Markdown(), "FAILED") {
		t.Fatalf("%+v", got)
	}
}

func TestOpenAddsTheLandscapeColumnToAnOlderFile(t *testing.T) {
	r := newRig(t, true)
	var path string
	r.q.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&path)
	if _, err := r.q.db.Exec(`ALTER TABLE pages DROP COLUMN landscape`); err != nil {
		t.Fatal(err)
	}
	r.q.Close()
	q, err := Open(strings.TrimSuffix(path, "/ai.db"), r.v, r.set, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, err := q.Assemble("x"); err != nil {
		t.Fatal(err)
	}
}
