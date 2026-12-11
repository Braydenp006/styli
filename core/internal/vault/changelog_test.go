package vault

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
	"time"
)

// The change log answers exactly as a look at every note does, whatever
// mix of edits, deletes, restores and purges came before.
func TestChangeLogAgreesWithAFullLook(t *testing.T) {
	v, root := open(t)
	rng := rand.New(rand.NewSource(1))
	var ids []string
	check := func(step int) {
		t.Helper()
		v.mu.Lock()
		defer v.mu.Unlock()
		for since := uint64(0); since <= v.seq; since++ {
			full := v.changeEntries(since)
			got, ok := v.recentChanges(since)
			if !ok {
				continue
			}
			if len(full) == 0 && len(got) == 0 {
				continue
			}
			if !reflect.DeepEqual(full, got) {
				t.Fatalf("step %d since %d:\n full %v\n log  %v", step, since, full, got)
			}
		}
	}
	for step := 0; step < 400; step++ {
		switch op := rng.Intn(6); {
		case op == 0 || len(ids) == 0:
			g := must(v.CreateNote(fmt.Sprintf("n%d.md", step), []byte("x")))
			ids = append(ids, g.ID)
		case op <= 2:
			id := ids[rng.Intn(len(ids))]
			if _, ver, err := v.ReadNote(id); err == nil {
				must(v.WriteNote(id, []byte(fmt.Sprint(step)), ver))
			}
		case op == 3:
			v.Trash(ids[rng.Intn(len(ids))])
		case op == 4:
			v.Restore(ids[rng.Intn(len(ids))], "")
		case op == 5:
			v.Purge(time.Now().Add(time.Hour), false)
		}
		check(step)
		if step == 200 { // and after the vault is opened again
			v = must(Open(root))
		}
	}
}
