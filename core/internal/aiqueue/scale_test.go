package aiqueue

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestScale times the queue's rounds on a big made-up vault, as TestScale in internal/web does the page's calls:
// STYLI_SCALE=5000 go test -v -run TestScale ./internal/aiqueue
func TestScale(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("STYLI_SCALE"))
	if n == 0 {
		t.Skip("set STYLI_SCALE to a number of notes")
	}
	w := newWrig(t, "text")
	rnd := rand.New(rand.NewSource(1))
	vec := func() []float32 {
		v := make([]float32, 768)
		for i := range v {
			v[i] = float32(rnd.NormFloat64())
		}
		return unit(v)
	}
	e := newEmb(t, vec())
	for i := 0; i < n; i++ { // no two alike, so no pair is asked about
		e.vecs = append(e.vecs, marked{fmt.Sprintf("note %d.", i), vec()})
	}
	w.linker(e)
	for i := 0; i < n; i++ {
		if _, err := w.v.CreateNote(fmt.Sprintf("Topic %02d/Note %05d.md", i%97, i), []byte(fmt.Sprintf("note %d.", i))); err != nil {
			t.Fatal(err)
		}
	}
	groups, err := w.v.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups[100:] {
		_, hash, _ := w.q.textHash(g)
		if err := w.q.keepVector(g.ID, hash, "embed", vec()); err != nil {
			t.Fatal(err)
		}
	}
	w.link() // the hundred new notes' idle clocks start
	took := func(name string, times int, f func()) {
		start := time.Now()
		for i := 0; i < times; i++ {
			f()
		}
		fmt.Printf("%-34s %10.2f ms\n", name, float64(time.Since(start).Microseconds())/1000/float64(times))
	}
	took("linker, nothing to do", 5, w.link)
	took("scan, vault unchanged", 5, func() { w.q.Scan() })
	took("scan, one note changed", 5, func() {
		rnd.Int()
		w.v.CreateNote(fmt.Sprintf("x%d.md", rnd.Int()), []byte("x"))
		w.q.Scan()
	})
	took("filer, nothing to do", 5, func() { w.q.file(context.Background()) })
	w.advance(time.Hour)
	took("link 100 notes", 1, func() { w.q.forceUntil.Store(w.now.Add(time.Hour).Unix()); w.link() })
	took("suggested paths", 1, func() { w.q.suggestPaths(context.Background()) })
}
