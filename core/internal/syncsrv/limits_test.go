package syncsrv

import (
	"fmt"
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
