package aiqueue

import (
	"reflect"
	"testing"
)

// A saved layout comes back as saved, and saving again replaces it whole.
func TestLayout(t *testing.T) {
	r := newRig(t, false)
	if got, err := r.q.Layout(); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	one := map[string][3]float64{"a": {1, 2, 0.25}, "b": {-3.5, 4, -1}}
	if err := r.q.SaveLayout(one); err != nil {
		t.Fatal(err)
	}
	if got, err := r.q.Layout(); err != nil || !reflect.DeepEqual(got, one) {
		t.Fatal(got, err)
	}
	two := map[string][3]float64{"b": {5, 6, 0.5}}
	if err := r.q.SaveLayout(two); err != nil {
		t.Fatal(err)
	}
	if got, err := r.q.Layout(); err != nil || !reflect.DeepEqual(got, two) {
		t.Fatal(got, err)
	}
}
