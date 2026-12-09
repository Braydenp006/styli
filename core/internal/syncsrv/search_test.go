package syncsrv

import (
	"fmt"
	"net/http"
	"testing"
)

func TestSearch(t *testing.T) {
	e := setup(t)
	h := e.upload(t, "# Pushed\nsample words about otters")
	body := fmt.Sprintf(`{"base":0,"note":{"path":"a.md","version":%q},"files":[]}`, h)
	if res := e.do(t, "PUT", "/sync/v1/groups/"+devID, body, nil); res.StatusCode != 200 {
		t.Fatalf("commit: %d", res.StatusCode)
	}
	var out struct {
		Hits []struct{ ID, Title, Path, Snippet string } `json:"hits"`
	}
	if res := e.do(t, "GET", "/sync/v1/search?q=otters", "", &out); res.StatusCode != 200 || len(out.Hits) != 1 || out.Hits[0].ID != devID || out.Hits[0].Path != "a.md" || out.Hits[0].Snippet == "" {
		t.Fatalf("%d %+v", res.StatusCode, out)
	}
	if res := e.do(t, "GET", "/sync/v1/search?q=badgers", "", &out); res.StatusCode != 200 || len(out.Hits) != 0 {
		t.Fatalf("no match: %+v", out)
	}
	if res := e.do(t, "GET", "/sync/v1/search?q=+", "", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty query: %d", res.StatusCode)
	}
}
