package audire

import "testing"

func TestVTTClockTooBigIsRefused(t *testing.T) {
	for _, s := range []string{"999999999:00:00.000", "9223372036854775807:00.000", "00:9223372036854775807:59.000"} {
		if d, ok := parseVTTTime(s); ok {
			t.Errorf("%s: %v", s, d)
		}
	}
	if d, ok := parseVTTTime("10:00:01.5"); !ok || d.Seconds() != 36001.5 {
		t.Fatal(d, ok)
	}
}
