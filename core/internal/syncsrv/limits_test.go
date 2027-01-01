package syncsrv

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

func limit[T any](t *testing.T, p *T, v T) {
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

// A device can't fill the atrium's disk with uploads it never commits: past
// its limit it is told to try again later, and a commit frees the room.
func TestUploadsPerDeviceAreLimited(t *testing.T) {
	e := setup(t)
	limit(t, &DeviceStaged, 100)
	a, b := strings.Repeat("a", 60), strings.Repeat("b", 60)
	ha := e.upload(t, a)
	res := e.raw(t, "PUT", "/sync/v1/blobs/"+hash(b), b, nil)
	if res.StatusCode != 503 || res.Header.Get("Retry-After") == "" {
		t.Fatalf("over the limit: %d", res.StatusCode)
	}
	// The same upload again still fits: it is counted once.
	e.upload(t, a)
	// Committing the first frees its room.
	if _, err := e.v.Apply("aaaaaaaaaaaaaaaaaaaaaaaaaa", 0, vault.Group{Note: &vault.File{Path: "a.md", Version: ha}, Files: []vault.File{}}); err != nil {
		t.Fatal(err)
	}
	e.upload(t, b)
	// A resumed upload is counted at its whole size.
	c := strings.Repeat("c", 80)
	if res := e.raw(t, "PUT", "/sync/v1/blobs/"+hash(c), c[10:], map[string]string{"Content-Range": "bytes 10-79/80"}); res.StatusCode != 503 {
		t.Fatalf("resumed over the limit: %d", res.StatusCode)
	}
}

// Uploads stop before the disk runs out.
func TestUploadsLeaveFreeSpace(t *testing.T) {
	e := setup(t)
	if _, ok := e.v.FreeSpace(); !ok {
		t.Skip("free space can't be told here")
	}
	limit(t, &FreeFloor, 1<<62)
	if res := e.raw(t, "PUT", "/sync/v1/blobs/"+hash("x"), "x", nil); res.StatusCode != 503 {
		t.Fatalf("disk full: %d", res.StatusCode)
	}
}

// Recovery copies for notes the atrium doesn't have are limited per device;
// copies for notes in its trash are not.
func TestRecoveryForUnknownNotesIsLimited(t *testing.T) {
	e := setup(t)
	limit(t, &UnknownCandidates, 2)
	body := fmt.Sprintf(`{"note":{"path":"a.md","version":%q},"files":[]}`, e.upload(t, "edited offline"))
	post := func(id string) int {
		return e.do(t, "POST", "/sync/v1/groups/"+id+"/recovery", body, nil).StatusCode
	}
	for i, id := range []string{"aaaaaaaaaaaaaaaaaaaaaaaaab", "aaaaaaaaaaaaaaaaaaaaaaaaac"} {
		if got := post(id); got != 200 {
			t.Fatalf("unknown %d: %d", i, got)
		}
	}
	if got := post("aaaaaaaaaaaaaaaaaaaaaaaaad"); got != 503 {
		t.Fatalf("past the limit: %d", got)
	}
	g, _ := e.v.CreateNote("b.md", []byte("b"))
	e.v.Trash(g.ID)
	if got := post(g.ID); got != 200 {
		t.Fatalf("note in the trash: %d", got)
	}
	// Once one is restored, there is room again.
	cs, _ := e.v.ListCandidates()
	if _, err := e.v.RestoreCandidate(cs[0].Key, ""); err != nil {
		t.Fatal(err)
	}
	e.upload(t, "edited offline") // the restore used the staged copy
	if got := post("aaaaaaaaaaaaaaaaaaaaaaaaad"); got != 200 {
		t.Fatalf("after a restore: %d", got)
	}
}

// sizeless hides a reader's length, so Go sends it chunked, with no size.
type sizeless struct{ r *strings.Reader }

func (s sizeless) Read(p []byte) (int, error) { return s.r.Read(p) }

// An upload with no size would count as 0 bytes against the device's limit
// and the free-space floor, so it is refused before anything is staged.
func TestUploadsWithoutASizeAreRefused(t *testing.T) {
	e := setup(t)
	limit(t, &DeviceStaged, 100)
	c := strings.Repeat("c", 90)
	req, _ := http.NewRequest("PUT", e.srv.URL+"/sync/v1/blobs/"+hash(c), sizeless{strings.NewReader(c)})
	res, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusLengthRequired {
		t.Fatalf("chunked upload: %d, want 411", res.StatusCode)
	}
	if _, ok, _ := e.v.BlobStaged(hash(c)); ok {
		t.Fatal("a refused upload was staged")
	}
}

// A commit is refused if any name in it, a notebook's deleted pages included,
// is one Windows can't use: a Windows device could never apply it.
func TestGroupPortableChecksEveryName(t *testing.T) {
	ver := strings.Repeat("a", 64)
	ok := vault.Group{Dir: "nb.ext", Files: []vault.File{{Path: "nb.ext/p1.stylog", Version: ver}}, Gone: []vault.File{{Path: "nb.ext/p2.stylog", Version: ver}}}
	if !groupPortable(ok) {
		t.Fatal("a plain notebook should pass")
	}
	for _, g := range []vault.Group{
		{Note: &vault.File{Path: "CONOUT$.md", Version: ver}},
		{Note: &vault.File{Path: "n.md", Version: ver}, Files: []vault.File{{Path: "CONIN$", Version: ver}}},
		{Dir: "nb.ext", Gone: []vault.File{{Path: "nb.ext/CON.stylog", Version: ver}}},
	} {
		if groupPortable(g) {
			t.Errorf("%+v should not be portable", g)
		}
	}
}

// One device can't pile up copies of one note; other notes still go in.
func TestRecoveryCopiesOfOneNoteAreLimited(t *testing.T) {
	e := setup(t)
	limit(t, &NoteCandidates, 2)
	a, _ := e.v.CreateNote("a.md", []byte("a"))
	b, _ := e.v.CreateNote("b.md", []byte("b"))
	e.v.Trash(a.ID)
	e.v.Trash(b.ID)
	post := func(id, text string) int {
		body := fmt.Sprintf(`{"note":{"path":"a.md","version":%q},"files":[]}`, e.upload(t, text))
		return e.do(t, "POST", "/sync/v1/groups/"+id+"/recovery", body, nil).StatusCode
	}
	for _, c := range []struct {
		id, text string
		want     int
	}{{a.ID, "1", 200}, {a.ID, "2", 200}, {a.ID, "3", 503}, {b.ID, "1", 200}} {
		if got := post(c.id, c.text); got != c.want {
			t.Fatalf("%s %s: %d, want %d", c.id, c.text, got, c.want)
		}
	}
}
