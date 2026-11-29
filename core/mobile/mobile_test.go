package mobile

import (
	"strings"
	"testing"
)

func TestRenderMarkdownMatchesTheWebUIsRenderer(t *testing.T) {
	got, err := RenderMarkdown("# Hi\n\n- [x] done\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n<script>x()</script>\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h1>Hi</h1>", `type="checkbox"`, "<table>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "<script") {
		t.Errorf("raw HTML was kept: %s", got)
	}
}

func TestVersionNamesTheCore(t *testing.T) {
	if !strings.HasPrefix(Version(), "styli core") {
		t.Fatal(Version())
	}
}
