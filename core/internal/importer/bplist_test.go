package importer

import (
	"encoding/binary"
	"testing"
)

// bplistArrays builds a binary plist of n objects where object i is the
// two-element list [i+1, i+1] and the last is the integer 1.
func bplistArrays(n int) []byte {
	b := []byte("bplist00")
	offs := make([]int, n)
	for i := 0; i < n-1; i++ {
		offs[i] = len(b)
		b = append(b, 0xA2, byte(i+1), byte(i+1))
	}
	offs[n-1] = len(b)
	b = append(b, 0x10, 0x01)
	table := len(b)
	for _, o := range offs {
		b = append(b, byte(o))
	}
	t := make([]byte, 32)
	t[6], t[7] = 1, 1 // offset and reference sizes
	binary.BigEndian.PutUint64(t[8:], uint64(n))
	binary.BigEndian.PutUint64(t[24:], uint64(table))
	return append(b, t...)
}

// Lists that share a list are expanded each time, so 40 levels would mean
// 2^40 reads from a file of about 200 bytes. That must be refused quickly.
func TestBplistRefusesSharedExpansion(t *testing.T) {
	if _, err := parseBplist(bplistArrays(40)); err == nil {
		t.Fatal("a plist that expands to 2^40 values should be refused")
	}
	v, err := parseBplist(bplistArrays(3)) // [[1, 1], [1, 1]]: small and fine
	if err != nil {
		t.Fatal(err)
	}
	if l, ok := v.([]any); !ok || len(l) != 2 {
		t.Fatalf("got %#v", v)
	}
}
