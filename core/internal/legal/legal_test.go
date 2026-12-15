package legal

import (
	"strings"
	"testing"
)

// Each document the apps ask for is built in and starts with its heading; any other name gives nothing.
func TestText(t *testing.T) {
	for name, heading := range map[string]string{"privacy": "# Privacy policy", "accessibility": "# Accessibility statement", "licences": "Open-source licences"} {
		if got := Text(name); !strings.HasPrefix(got, heading) {
			t.Errorf("Text(%q) starts %q, want %q", name, got[:min(len(got), 40)], heading)
		}
	}
	if got := Text("../privacy.md"); got != "" {
		t.Errorf("unknown name gave %d bytes", len(got))
	}
}
