package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

func inkHeader() string {
	var b bytes.Buffer
	protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: ink.Version}}})
	return b.String()
}

func inkStroke(writer string) string {
	var b bytes.Buffer
	protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: writer, Seq: 1, Id: []byte(writer),
		Kind: &inkpb.Event_StrokeAdded{StrokeAdded: &inkpb.StrokeAdded{Width: 30}}}}})
	return b.String()
}

const (
	hex16    = "0123456789abcdef"
	copyPage = "conflict-page-001-" + hex16 + ".stylog"
	newPage  = "page-0019-" + hex16 + ".stylog"
)

var (
	onBoth = inkHeader() + inkStroke("start")
	theirs = onBoth + inkStroke("atrium")
	ours   = onBoth + inkStroke("device")
)

// clash puts a flagged notebook with the page and a conflict copy of it.
func clash(t *testing.T, page, copyName, pageText, copyText string) (*nb, Group, Clash) {
	t.Helper()
	n := newNb(t)
	n.put("N.ink/page-002.stylog", inkHeader()+inkStroke("other"))
	n.put("N.ink/"+page, pageText)
	n.put("N.ink/"+copyName, copyText)
	n.scan()
	g := n.only()
	if err := n.SetConflict(g.ID, true); err != nil {
		t.Fatal(err)
	}
	g = n.get(g.ID)
	cs := g.Clashes()
	if len(cs) != 1 || cs[0].Page != page || cs[0].Copy != copyName {
		t.Fatalf("%+v", cs)
	}
	return n, g, cs[0]
}

func clashOfPage(t *testing.T) (*nb, Group, Clash) { return clash(t, p1, copyPage, theirs, ours) }

// What each choice leaves in the folder (name: content) and in .deleted.
var settlings = []struct {
	name, page, copyName string
	choice               ClashChoice
	live, aside          map[string]string
}{
	{"atrium", p1, copyPage, ClashAtrium, map[string]string{p1: theirs}, map[string]string{copyPage: ours}},
	{"device", p1, copyPage, ClashDevice, map[string]string{newPage: ours}, map[string]string{p1: theirs, copyPage: ours}},
	{"both", p1, copyPage, ClashBoth, map[string]string{p1: theirs, newPage: ours}, map[string]string{copyPage: ours}},
	{"merge", p1, copyPage, ClashMerge, map[string]string{p1: theirs + inkStroke("device")}, map[string]string{copyPage: ours}},
	{"random name", "page-001-aaaaaaaaaaaaaaaa.stylog", "conflict-page-001-aaaaaaaaaaaaaaaa-" + hex16 + ".stylog", ClashDevice,
		map[string]string{newPage: ours}, map[string]string{"page-001-aaaaaaaaaaaaaaaa.stylog": theirs}},
	{"keep a deleted page", p1, "conflict-deleted-page-001-" + hex16 + ".stylog", ClashKeep, map[string]string{p1: theirs}, map[string]string{"conflict-deleted-page-001-" + hex16 + ".stylog": ours}},
	{"delete it", p1, "conflict-deleted-page-001-" + hex16 + ".stylog", ClashDelete, map[string]string{}, map[string]string{p1: theirs}},
	{"the atrium's cover", Cover, "conflict-cover-" + hex16 + ".stylog", ClashAtrium, map[string]string{Cover: theirs}, nil},
	{"the device's cover", Cover, "conflict-cover-" + hex16 + ".stylog", ClashDevice, map[string]string{Cover: ours}, nil},
}

func TestSettle(t *testing.T) {
	for _, s := range settlings {
		check := func(t *testing.T, n *nb, g Group, at string) {
			t.Helper()
			tr := n.tree()
			for name, text := range s.live {
				if tr["N.ink/"+name] != text {
					t.Fatalf("%s: %s is %q", at, name, tr["N.ink/"+name])
				}
			}
			for name, text := range s.aside {
				if tr["N.ink/.deleted/"+name] != text || tr["N.ink/"+name] != "" {
					t.Fatalf("%s: %s is not set aside", at, name)
				}
			}
			got := n.get(g.ID)
			if got.Conflict || len(got.Clashes()) != 0 || len(got.Files) != len(s.live)+1 {
				t.Fatalf("%s: %+v", at, got)
			}
			if ch := n.scan(); len(ch) != 0 {
				t.Fatalf("%s: the scan disagrees: %v", at, ch)
			}
		}
		// Both versions are always somewhere a person can get to: in a file, or the history.
		safe := func(t *testing.T, n *nb, g Group, at string) {
			t.Helper()
			have := n.logs()
			for _, l := range []string{theirs, ours} {
				kept := have[l] || have[theirs+inkStroke("device")]
				if s.page == Cover {
					for _, v := range n.versions(g.ID, Cover) {
						kept = kept || v == l
					}
				}
				if !kept {
					t.Fatalf("%s: a version is gone: %v", at, n.tree())
				}
			}
		}
		t.Run(s.name, func(t *testing.T) {
			n, g, c := clash(t, s.page, s.copyName, theirs, ours)
			off := false
			if err := n.SetHistory(g.ID, &off); err != nil { // kept even with history off
				t.Fatal(err)
			}
			if _, err := n.SettleClash(g.ID, c, s.choice); err != nil {
				t.Fatal(err)
			}
			safe(t, n, g, "settled")
			check(t, n, g, "settled")
			if _, err := n.SettleClash(g.ID, c, s.choice); !errors.Is(err, ErrConflict) {
				t.Fatal("settled twice:", err)
			}
			for i := 1; ; i++ {
				n, g, c := clash(t, s.page, s.copyName, theirs, ours)
				if !crashApply(n.root, i, func() { n.SettleClash(g.ID, c, s.choice) }) {
					if i < 3 {
						t.Fatal("too few writes", i)
					}
					break
				}
				at := fmt.Sprint("write ", i)
				n2 := openNb(t, n.root)
				safe(t, n2, g, at)
				n2.scan()
				n2.only()
				if cs := n2.get(g.ID).Clashes(); len(cs) == 1 { // not begun: it can be done again
					if _, err := n2.SettleClash(g.ID, cs[0], s.choice); err != nil {
						t.Fatal(at, err)
					}
				}
				safe(t, n2, g, at)
				check(t, n2, g, at)
			}
		})
	}
}

func TestMergedPreview(t *testing.T) {
	n, g, c := clashOfPage(t)
	before := fmt.Sprint(n.tree())
	if b, err := n.Merged(g.ID, c); err != nil || string(b) != theirs+inkStroke("device") {
		t.Fatalf("%q %v", b, err)
	}
	if fmt.Sprint(n.tree()) != before {
		t.Fatal("a preview changed something")
	}
}

// Nothing is changed when what the person saw is not what is there, or the
// choice cannot be carried out.
func TestSettleRefused(t *testing.T) {
	all := []ClashChoice{ClashAtrium, ClashDevice, ClashBoth, ClashMerge}
	for _, r := range []struct {
		name    string
		before  func(n *nb, c *Clash)
		choices []ClashChoice
		want    error
	}{
		{"another copy was shown", func(n *nb, c *Clash) { c.CopyVersion = c.PageVersion }, all, ErrConflict},
		{"another page was shown", func(n *nb, c *Clash) { c.PageVersion = c.CopyVersion }, all, ErrConflict},
		{"the page was written on, scanned", func(n *nb, c *Clash) { n.put("N.ink/"+p1, theirs+inkStroke("since")); n.scan() }, all, ErrConflict},
		{"the page was written on, not scanned", func(n *nb, c *Clash) { n.put("N.ink/"+p1, theirs+inkStroke("since")) },
			[]ClashChoice{ClashAtrium, ClashDevice, ClashMerge}, ErrConflict},
		{"the copy was written on, not scanned", func(n *nb, c *Clash) { n.put("N.ink/"+copyPage, ours+inkStroke("since")) }, all, ErrConflict},
		{"the page is missing", func(n *nb, c *Clash) { os.Remove(n.p("N.ink/" + p1)) },
			[]ClashChoice{ClashAtrium, ClashDevice, ClashMerge}, ErrMissingFile},
		{"the copy is missing", func(n *nb, c *Clash) { os.Remove(n.p("N.ink/" + copyPage)) }, all, ErrMissingFile},
		{"not a choice", func(n *nb, c *Clash) {}, []ClashChoice{ClashKeep, ClashDelete, "", "x"}, ErrBadChoice},
	} {
		for _, choice := range r.choices {
			t.Run(r.name+"/"+string(choice), func(t *testing.T) {
				n, g, c := clashOfPage(t)
				r.before(n, &c)
				tree, rec := fmt.Sprint(n.tree()), fmt.Sprint(n.get(g.ID))
				if _, err := n.SettleClash(g.ID, c, choice); !errors.Is(err, r.want) {
					t.Fatal(err)
				}
				if fmt.Sprint(n.tree()) != tree || fmt.Sprint(n.get(g.ID)) != rec {
					t.Fatal("something changed")
				}
			})
		}
	}
}

// A log the app could not read never becomes a page, which would close the
// notebook to it, but the other one can be kept.
func TestSettleDamagedCopy(t *testing.T) {
	for _, bad := range []string{"", "\x05junk!" + ours, ours + "\x03\xff\xff\xff" + inkStroke("after")} {
		for _, choice := range []ClashChoice{ClashDevice, ClashBoth, ClashMerge, ClashAtrium} {
			n, g, c := clash(t, p1, copyPage, theirs, bad)
			_, err := n.SettleClash(g.ID, c, choice)
			if choice == ClashAtrium && err != nil || choice != ClashAtrium && !errors.Is(err, ErrCannotSettle) {
				t.Fatalf("%q %s: %v", bad, choice, err)
			}
			if !n.logs()[theirs] {
				t.Fatal("the page is gone")
			}
		}
	}
}

// Two conflicts: the flag stays until both are settled. A picture kept twice
// keeps it too, until a person marks it.
func TestSettleLeavesTheOthersFlagged(t *testing.T) {
	n, g, _ := clashOfPage(t)
	n.put("N.ink/conflict-page-002-"+hex16+".stylog", ours)
	n.put("N.ink/pictures/aa-conflict-"+hex16+".jpg", "a picture")
	n.scan()
	for i := 0; i < 2; i++ {
		c := n.get(g.ID).Clashes()[0]
		got, err := n.SettleClash(g.ID, c, ClashAtrium)
		if err != nil || !got.Conflict {
			t.Fatal(i, got, err)
		}
	}
	if err := n.SetConflict(g.ID, false); err != nil {
		t.Fatal(err)
	}
}

// Three devices changed the page: one copy is kept in its place, then the other.
func TestSettleTwoCopiesOfOnePage(t *testing.T) {
	n, g, c := clashOfPage(t)
	second := "conflict-page-001-fedcba9876543210.stylog"
	third := onBoth + inkStroke("third")
	n.put("N.ink/"+second, third)
	n.scan()
	if _, err := n.SettleClash(g.ID, c, ClashDevice); err != nil {
		t.Fatal(err)
	}
	c = n.get(g.ID).Clashes()[0]
	if c.PageVersion != "" {
		t.Fatalf("%+v", c)
	}
	if _, err := n.SettleClash(g.ID, c, ClashMerge); !errors.Is(err, ErrBadChoice) {
		t.Fatal(err)
	}
	if _, err := n.SettleClash(g.ID, c, ClashBoth); err != nil {
		t.Fatal(err)
	}
	tr := n.tree()
	if tr["N.ink/"+newPage] != ours || tr["N.ink/page-0019-fedcba9876543210.stylog"] != third || tr["N.ink/.deleted/"+p1] != theirs {
		t.Fatal(tr)
	}
}

type refuses struct{}

func (refuses) Free(string) bool       { return false }
func (refuses) Hold(string) bool       { return false }
func (refuses) Release(string, string) {}

func TestSettleOpenNotebook(t *testing.T) {
	n, g, c := clashOfPage(t)
	n.Vault.keeper = refuses{}
	if _, err := n.SettleClash(g.ID, c, ClashDevice); !errors.Is(err, ErrInUse) {
		t.Fatal(err)
	}
	if n.tree()["N.ink/"+copyPage] != ours || !strings.Contains(names(n.get(g.ID)), copyPage) {
		t.Fatal("changed while open")
	}
}

// The same conflict comes back after its copy became a page that was drawn on.
func TestSettleAgainKeepsWhatWasDrawn(t *testing.T) {
	for _, choice := range []ClashChoice{ClashDevice, ClashBoth} {
		n, g, c := clashOfPage(t)
		if _, err := n.SettleClash(g.ID, c, ClashBoth); err != nil {
			t.Fatal(err)
		}
		drawn := ours + inkStroke("since")
		n.put("N.ink/"+newPage, drawn)
		n.put("N.ink/"+copyPage, ours)
		n.scan()
		if _, err := n.SettleClash(g.ID, n.get(g.ID).Clashes()[0], choice); err != nil {
			t.Fatal(err)
		}
		if got := n.tree()["N.ink/"+newPage]; got != drawn {
			t.Fatalf("%s: %q", choice, got)
		}
	}
}
