package syncsrv

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"styli/core/internal/aiqueue"
)

type fakeMeaning struct {
	hits []aiqueue.MeaningHit
	err  error
}

func (f *fakeMeaning) SearchMeaning(ctx context.Context, words string, limit int) ([]aiqueue.MeaningHit, error) {
	return f.hits, f.err
}

// A device asks the atrium for notes close in meaning: they come back best first, in /sync/v1/search's shape, and a
// note the queue names that is not in the vault is left out.
func TestSearchMeaning(t *testing.T) {
	e := setup(t)
	h := e.upload(t, "# Pushed\nsample words about otters")
	body := fmt.Sprintf(`{"base":0,"note":{"path":"a.md","version":%q},"files":[]}`, h)
	if res := e.do(t, "PUT", "/sync/v1/groups/"+devID, body, nil); res.StatusCode != 200 {
		t.Fatalf("commit: %d", res.StatusCode)
	}
	if res := e.do(t, "GET", "/sync/v1/search/meaning?q=otters", "", nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("no queue: %d", res.StatusCode)
	}
	fake := &fakeMeaning{hits: []aiqueue.MeaningHit{{ID: "gone", Score: 0.9}, {ID: devID, Score: 0.5}}}
	srv := httptest.NewServer(newHandler(Deps{Vault: e.v, Store: e.st, Meaning: fake, Logf: t.Logf, Version: "test"}))
	t.Cleanup(srv.Close)
	m := &env{e.v, e.st, srv}
	var out struct {
		Hits []struct{ ID, Title, Path string } `json:"hits"`
	}
	if res := m.do(t, "GET", "/sync/v1/search/meaning?q=river+animals", "", &out); res.StatusCode != 200 || len(out.Hits) != 1 || out.Hits[0].ID != devID || out.Hits[0].Path != "a.md" || out.Hits[0].Title != "Pushed" {
		t.Fatalf("%d %+v", res.StatusCode, out)
	}
	if res := m.do(t, "GET", "/sync/v1/search/meaning?q=+", "", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty query: %d", res.StatusCode)
	}
	fake.err = aiqueue.ErrNoMeaning
	if res := m.do(t, "GET", "/sync/v1/search/meaning?q=otters", "", nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("no linking reader: %d", res.StatusCode)
	}
}
