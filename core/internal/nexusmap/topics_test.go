package nexusmap

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestMulberry32(t *testing.T) {
	rand := Mulberry32(1)
	want := []float64{0.6270739405881613, 0.002735721180215478, 0.5274470399599522}
	for i, w := range want {
		if got := rand(); got != w {
			t.Fatalf("value %d = %v, want %v", i, got, w)
		}
	}
}

type denseSample struct {
	Count int    `json:"count"`
	Edges []Edge `json:"edges"`
}

type denseWeb struct {
	Topics []int      `json:"topics"`
	Order  []float64  `json:"order"`
	Saved  []*float64 `json:"saved"`
	Tones  []float64  `json:"tones"`
}

func loadDense(t *testing.T) (denseSample, denseWeb) {
	t.Helper()
	var sample denseSample
	var web denseWeb
	for name, into := range map[string]any{"dense.json": &sample, "dense-web.json": &web} {
		raw, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := json.Unmarshal(raw, into); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
	}
	return sample, web
}

func TestFindTopicsDense(t *testing.T) {
	sample, web := loadDense(t)
	got := FindTopics(sample.Count, sample.Edges, 1)
	if !reflect.DeepEqual(got, web.Topics) {
		for i := range got {
			if i >= len(web.Topics) || got[i] != web.Topics[i] {
				t.Fatalf("topics differ at note %d: got %d, want %v", i, got[i], web.Topics)
			}
		}
		t.Fatalf("topics differ in length: got %d, want %d", len(got), len(web.Topics))
	}
}

func TestOrderTopicsDense(t *testing.T) {
	sample, web := loadDense(t)
	got := OrderTopics(web.Topics, sample.Edges)
	if len(got) != len(web.Order) {
		t.Fatalf("order length %d, want %d", len(got), len(web.Order))
	}
	for i := range got {
		if got[i] != web.Order[i] {
			t.Fatalf("order differs at topic %d: got %v, want %v", i, got[i], web.Order[i])
		}
	}
}

func TestKeepTonesDense(t *testing.T) {
	_, web := loadDense(t)
	got := KeepTones(web.Topics, web.Saved, web.Order)
	if len(got) != len(web.Tones) {
		t.Fatalf("tones length %d, want %d", len(got), len(web.Tones))
	}
	for i := range got {
		if got[i] != web.Tones[i] {
			t.Fatalf("tones differ at topic %d: got %v, want %v", i, got[i], web.Tones[i])
		}
	}
}

func TestFindTopicsHandmade(t *testing.T) {
	for i, got := range FindTopics(4, nil, 1) {
		if got != -1 {
			t.Fatalf("note %d = %d, want -1 without edges", i, got)
		}
	}
	if got := FindTopics(0, nil, 1); len(got) != 0 {
		t.Fatalf("no notes gave %v, want empty", got)
	}
	pair := FindTopics(2, []Edge{{A: 0, B: 1, Score: 0.5}}, 1)
	if !reflect.DeepEqual(pair, []int{0, 0}) {
		t.Fatalf("lone pair = %v, want one topic", pair)
	}
}

func TestTopicInputsUnchanged(t *testing.T) {
	topics := []int{0, 0, 1, 1}
	edges := []Edge{{A: 0, B: 1, Score: 0.9}, {A: 1, B: 2, Score: 0.4}}
	topicsCopy := append([]int(nil), topics...)
	edgesCopy := append([]Edge(nil), edges...)
	FindTopics(4, edges, 1)
	MergeSmallTopics(topics, edges, 2)
	OrderTopics(topics, edges)
	if !reflect.DeepEqual(topics, topicsCopy) {
		t.Fatalf("topics changed to %v", topics)
	}
	if !reflect.DeepEqual(edges, edgesCopy) {
		t.Fatalf("edges changed to %v", edges)
	}
}

func TestOrderTopicsHandmade(t *testing.T) {
	if got := OrderTopics([]int{0, 0, 0}, nil); !reflect.DeepEqual(got, []float64{0}) {
		t.Fatalf("one topic = %v, want [0]", got)
	}
	if got := OrderTopics(nil, nil); len(got) != 0 {
		t.Fatalf("no topics = %v, want empty", got)
	}
	if got := OrderTopics([]int{0, 0, 1, 1}, []Edge{{A: 0, B: 2, Score: 0.9}}); !reflect.DeepEqual(got, []float64{0, 1}) {
		t.Fatalf("two topics = %v, want [0 1]", got)
	}
}

func TestKeepTonesHandmade(t *testing.T) {
	half, quarter, lower, higher := 0.5, 0.25, 0.3, 0.7
	majority := KeepTones([]int{0, 0, 0}, []*float64{&half, &half, &quarter}, []float64{0.1})
	if !reflect.DeepEqual(majority, []float64{0.5}) {
		t.Fatalf("majority tone = %v, want [0.5]", majority)
	}
	tie := KeepTones([]int{0, 0}, []*float64{&higher, &lower}, []float64{0.9})
	if !reflect.DeepEqual(tie, []float64{0.3}) {
		t.Fatalf("tied tone = %v, want the lower [0.3]", tie)
	}
	none := KeepTones([]int{-1, -1}, []*float64{nil, nil}, []float64{0.4})
	if !reflect.DeepEqual(none, []float64{0.4}) {
		t.Fatalf("no saved tone = %v, want the fallback [0.4]", none)
	}
}
