package syncdev

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"strings"
	"styli/core/internal/vault"
	"testing"
)

// Attached files that two devices changed: whatever either of them holds is in the note afterwards.

func attach(t *testing.T, d *device, id, name, s string) {
	t.Helper()
	must(d.v.AddFile(id, name, strings.NewReader(s)))
}

// replaced writes over a file as another app would, and scans.
func replaced(t *testing.T, d *device, p, s string) {
	t.Helper()
	must(0, os.WriteFile(filepath.Join(d.root, p), []byte(s), 0o600))
	must2(d.v.Rescan())
}

func holdsAll(t *testing.T, where, root string, wants ...string) {
	t.Helper()
	files := tree(t, root)
	have := map[string]bool{}
	for _, s := range files {
		have[s] = true
	}
	for _, w := range wants {
		if !have[w] {
			t.Fatalf("%s lost %q: %v", where, w, files)
		}
	}
}

// attachCases: from a synced note with a.png "A" and b.png "B", what each device does, and what must be there after.
var attachCases = []struct {
	name   string
	d1, d2 func(t *testing.T, d *device, id string)
	want   []string
}{
	{"content that moved to a file the other changed", // the atrium has A too, in the place this merge replaces
		func(t *testing.T, d *device, id string) { replaced(t, d, "a.png", "A1"); replaced(t, d, "b.png", "A") },
		func(t *testing.T, d *device, id string) { replaced(t, d, "b.png", "B2") }, []string{"A1", "A", "B2"}},
	{"the same name added on both",
		func(t *testing.T, d *device, id string) { attach(t, d, id, "photo.png", "P1") },
		func(t *testing.T, d *device, id string) {
			attach(t, d, id, "diagram.png", "D2")
			attach(t, d, id, "photo.png", "P2")
		}, []string{"A", "B", "P1", "P2", "D2"}},
	{"names crossed over",
		func(t *testing.T, d *device, id string) {
			attach(t, d, id, "x.png", "X1")
			attach(t, d, id, "y.png", "Y1")
		},
		func(t *testing.T, d *device, id string) {
			attach(t, d, id, "y.png", "Y2")
			attach(t, d, id, "x.png", "X2")
		},
		[]string{"A", "B", "X1", "Y1", "X2", "Y2"}},
	{"names that differ only in case",
		func(t *testing.T, d *device, id string) { attach(t, d, id, "Photo.png", "P1") },
		func(t *testing.T, d *device, id string) { attach(t, d, id, "photo.png", "P2") }, []string{"A", "B", "P1", "P2"}},
	{"the same file added on both",
		func(t *testing.T, d *device, id string) { attach(t, d, id, "photo.png", "P") },
		func(t *testing.T, d *device, id string) { attach(t, d, id, "photo.png", "P") }, []string{"A", "B", "P"}},
	{"changed on both, and one added",
		func(t *testing.T, d *device, id string) {
			replaced(t, d, "a.png", "A1")
			attach(t, d, id, "c.png", "C1")
		},
		func(t *testing.T, d *device, id string) {
			replaced(t, d, "a.png", "A2")
			attach(t, d, id, "c.png", "C2")
		},
		[]string{"A1", "A2", "B", "C1", "C2"}},
}

func attached(t *testing.T) (*atrium, *device, *device, string) {
	a, d1, d2, g := synced(t)
	attach(t, d1, g.ID, "a.png", "A")
	attach(t, d1, g.ID, "b.png", "B")
	settle(t, a, d1, d2)
	return a, d1, d2, g.ID
}

func TestAttachmentsBothChanged(t *testing.T) {
	for _, c := range attachCases {
		t.Run(c.name, func(t *testing.T) {
			a, d1, d2, id := attached(t)
			c.d1(t, d1, id)
			c.d2(t, d2, id)
			noWaiting(t, d2.sync(t))
			noWaiting(t, d1.sync(t))
			settle(t, a, d1, d2)
			n := len(must(a.v.Get(id)).Files)
			if n != len(c.want) {
				t.Fatalf("%d files, want %d: %v", n, len(c.want), tree(t, a.v.Root()))
			}
			for w, root := range map[string]string{"the atrium": a.v.Root(), "d1": d1.root, "d2": d2.root} {
				holdsAll(t, w, root, c.want...)
			}
		})
	}
}

// The same with the merging device stopped before each file it writes, and with each request or reply dropped.
func TestAttachmentsBothChangedInterrupted(t *testing.T) {
	for _, c := range attachCases {
		for _, kind := range []string{"request", "reply"} {
			t.Run(c.name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				for k := 1; ; k++ {
					a, d1, d2, id := attached(t)
					c.d1(t, d1, id)
					c.d2(t, d2, id)
					d2.sync(t)
					d1.net.reset()
					if kind == "request" {
						d1.net.dropReq = k
					} else {
						d1.net.dropReply = k
					}
					d1.trySync()
					done := d1.net.requests() < k
					settle(t, a, d1, d2)
					holdsAll(t, fmt.Sprintf("the atrium, %s %d", kind, k), a.v.Root(), c.want...)
					if done {
						return
					}
				}
			})
		}
	}
}

func TestAttachmentsBothChangedCrash(t *testing.T) {
	for _, c := range attachCases {
		t.Run(c.name, func(t *testing.T) {
			for k := 1; ; k++ {
				a, d1, d2, id := attached(t)
				c.d1(t, d1, id)
				c.d2(t, d2, id)
				d2.sync(t)
				d1.writes(k)
				crashedNow, _ := d1.trySync()
				holdsAll(t, fmt.Sprintf("d1 right after crash %d", k), d1.root, localOnes(c.name)...)
				settle(t, a, d1, d2)
				holdsAll(t, fmt.Sprintf("the atrium, crash %d", k), a.v.Root(), c.want...)
				if !crashedNow {
					return
				}
			}
		})
	}
}

// localOnes is what d1 had before the merge that no one replaced: never gone from its disk, at any step.
func localOnes(name string) []string {
	return map[string][]string{"the same name added on both": {"A", "B", "P1"}, "names crossed over": {"A", "B", "X1", "Y1"}}[name]
}

// Random changes to attached files on two devices, round after round from a settled state.
func TestAttachmentsRandom(t *testing.T) {
	for seed := range uint64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 7))
			a, d1, d2, id := attached(t)
			next := 0
			for round := range 12 {
				keep := map[string]int{} // content now in the note: how many devices still hold it after their changes
				var made []string
				for _, d := range []*device{d1, d2} {
					for range 1 + r.IntN(3) {
						next++
						s := fmt.Sprintf("content %d%s", next, strings.Repeat(".", next)) // each its own length: a write within one clock tick shows in nothing else
						fs := must(d.v.Get(id)).Files
						f := fs[r.IntN(len(fs))]
						switch r.IntN(3) {
						case 0:
							name := []string{"p.png", "q.png", "P.png", "r.png"}[r.IntN(4)]
							if _, err := d.v.AddFile(id, name, strings.NewReader(s)); err != nil {
								continue // the name is taken
							}
						case 1:
							replaced(t, d, f.Path, s)
						case 2: // renamed by another app
							to := fmt.Sprintf("%s %d.png", []string{"p", "q", "P"}[r.IntN(3)], r.IntN(2))
							if _, err := os.Lstat(filepath.Join(d.root, to)); err == nil {
								continue // but beside one in another case, which the sync moves apart
							}
							must(0, os.Rename(filepath.Join(d.root, f.Path), filepath.Join(d.root, to)))
							must2(d.v.Rescan())
							continue
						}
						made = append(made, s)
					}
					files := tree(t, d.root)
					for p, s := range files {
						if path.Ext(p) == ".png" {
							keep[s]++
						}
					}
				}
				settle(t, a, d1, d2)
				for _, s := range made { // unless the same device wrote over it again
					if keep[s] > 0 {
						holdsAll(t, fmt.Sprintf("round %d: the atrium", round), a.v.Root(), s)
					}
				}
				for s, n := range keep {
					if n == 2 {
						holdsAll(t, fmt.Sprintf("round %d: the atrium", round), a.v.Root(), s)
					}
				}
			}
		})
	}
}

// Three devices that each added a file of the same name, and one that changed another.
func TestAttachmentsOnThreeDevices(t *testing.T) {
	a, d1, d2, id := attached(t)
	d3 := a.deviceWith(t, nil)
	settle(t, a, d1, d2, d3)
	attach(t, d1, id, "photo.png", "P1")
	attach(t, d2, id, "photo.png", "P2")
	replaced(t, d3, "a.png", "A3")
	attach(t, d3, id, "photo.png", "P3")
	settle(t, a, d1, d2, d3)
	files := tree(t, a.v.Root())
	if len(must(a.v.Get(id)).Files) != 5 || files["photo.png"] == "" || files["photo 2.png"] == "" || files["photo 3.png"] == "" {
		t.Fatalf("%v", files)
	}
	for _, d := range []*device{d1, d2, d3} {
		holdsAll(t, "a device", d.root, "A3", "B", "P1", "P2", "P3")
	}
}

// Names handed from one attached file to another, on one device: the other, which was away, and the atrium follow.
func TestAttachmentNamesHandedOver(t *testing.T) {
	ren := func(d *device, from, to string) {
		must(0, os.Rename(filepath.Join(d.root, from), filepath.Join(d.root, to)))
		must2(d.v.Rescan())
	}
	for _, c := range []struct {
		name  string
		steps []func(d *device, id string)
		want  map[string]string
	}{
		{"renamed, and a new one of its name", []func(d *device, id string){
			func(d *device, id string) { ren(d, "a.png", "old.png") },
			func(d *device, id string) { attach(t, d, id, "a.png", "NEW") },
		}, map[string]string{"old.png": "A", "a.png": "NEW", "b.png": "B"}},
		{"moved up by one", []func(d *device, id string){
			func(d *device, id string) { ren(d, "b.png", "c.png") },
			func(d *device, id string) { ren(d, "a.png", "b.png") },
		}, map[string]string{"b.png": "A", "c.png": "B"}},
		{"swapped", []func(d *device, id string){
			func(d *device, id string) { ren(d, "a.png", "t.png") },
			func(d *device, id string) { ren(d, "b.png", "a.png") },
			func(d *device, id string) { ren(d, "t.png", "b.png") },
		}, map[string]string{"b.png": "A", "a.png": "B"}},
	} {
		for _, each := range []bool{false, true} { // synced after every step, or once
			for _, kind := range []string{"", "request", "reply", "stop"} {
				t.Run(fmt.Sprintf("%s, each %v, %s", c.name, each, kind), func(t *testing.T) {
					for k := 1; ; k++ {
						a, d1, d2, id := attached(t)
						for _, s := range c.steps {
							s(d1, id)
							if each {
								noWaiting(t, d1.sync(t))
							}
						}
						noWaiting(t, d1.sync(t))
						d2.net.reset()
						switch kind {
						case "request":
							d2.net.dropReq = k
						case "reply":
							d2.net.dropReply = k
						case "stop":
							d2.writes(k)
						}
						stopped, _ := d2.trySync()
						done := kind == "" || kind == "stop" && !stopped || kind != "stop" && d2.net.requests() < k
						settle(t, a, d1, d2)
						for _, root := range []string{a.v.Root(), d1.root, d2.root} {
							f := tree(t, root)
							delete(f, "n.md")
							if fmt.Sprint(f) != fmt.Sprint(c.want) {
								t.Fatalf("%s %d: %v, want %v", kind, k, f, c.want)
							}
						}
						if done {
							return
						}
					}
				})
			}
		}
	}
}

// Two attached files whose names differ only in case, made by another app: the atrium has one, or neither, or the note
// itself is new. The sync numbers one and carries on, wherever it is stopped.
func TestAttachmentTwinsMovedApart(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(t *testing.T, a *atrium, d1, d2 *device, id string) string
	}{
		{"one renamed beside the other", func(t *testing.T, a *atrium, d1, d2 *device, id string) string {
			must(0, os.Rename(filepath.Join(d1.root, "a.png"), filepath.Join(d1.root, "B.png")))
			return id
		}},
		{"both new", func(t *testing.T, a *atrium, d1, d2 *device, id string) string {
			attach(t, d1, id, "c.png", "C")
			attach(t, d1, id, "d.png", "D")
			must(0, os.Rename(filepath.Join(d1.root, "d.png"), filepath.Join(d1.root, "C.png")))
			return id
		}},
		{"a new note", func(t *testing.T, a *atrium, d1, d2 *device, id string) string {
			g := must(d1.v.CreateNote("new.md", []byte("new")))
			attach(t, d1, g.ID, "c.png", "C")
			attach(t, d1, g.ID, "d.png", "D")
			must(0, os.Rename(filepath.Join(d1.root, "d.png"), filepath.Join(d1.root, "C.png")))
			return g.ID
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, d1, d2, id := attached(t)
			must(0, os.WriteFile(filepath.Join(d1.root, "Case"), nil, 0o600))
			if _, err := os.Lstat(filepath.Join(d1.root, "case")); err == nil {
				t.Skip("this disk takes both names for one file")
			}
			must(0, os.Remove(filepath.Join(d1.root, "Case")))
			id = c.make(t, a, d1, d2, id)
			must2(d1.v.Rescan())
			if g := must(d1.v.Get(id)); !g.HasTwins() {
				t.Fatalf("no twins to begin with: %+v", g.Files)
			}
			settle(t, a, d1, d2)
			for w, v := range map[string]*vault.Vault{"the atrium": a.v, "d1": d1.v, "d2": d2.v} {
				g := must(v.Get(id))
				if g.HasTwins() {
					t.Errorf("%s still has twins: %+v", w, g.Files)
				}
			}
			for w, root := range map[string]string{"the atrium": a.v.Root(), "d1": d1.root, "d2": d2.root} {
				holdsAll(t, w, root, "A", "B")
				if c.name != "one renamed beside the other" {
					holdsAll(t, w, root, "C", "D")
				}
			}
			if _, ok := tree(t, a.v.Root())["b.png"]; !ok {
				t.Error("the file that had its name lost it")
			}
		})
	}
}
