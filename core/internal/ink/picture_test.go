package ink

import (
	"strings"
	"testing"
)

func TestPictureName(t *testing.T) {
	hex := strings.Repeat("ab", 32)
	for name, ok := range map[string]bool{
		"pictures/" + hex + ".png": true, "pictures/" + hex + ".jpeg": true, "pictures/" + hex: false,
		"pictures/../../Download/x.apk": false, "../pictures/" + hex + ".png": false, "pictures/sub/" + hex + ".png": false,
		"pictures/" + strings.ToUpper(hex) + ".png": false, "pictures/" + hex + ".toolong": false, "": false,
	} {
		if PictureName(name) != ok {
			t.Errorf("%q: want %v", name, ok)
		}
	}
}
