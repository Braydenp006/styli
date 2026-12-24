package notesfolder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNotesFolder(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(k, home)
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, filepath.Join(home, "config"))
	}
	remembered := func(want string) {
		t.Helper()
		if got, err := Remembered(); err != nil || got != want {
			t.Fatalf("remembered %q, %v; want %q", got, err, want)
		}
	}
	remembered("")
	suggested, err := Suggested()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(suggested); !os.IsNotExist(err) {
		t.Fatal("the suggested folder was made before it was chosen")
	}
	if err := Use(suggested); err != nil {
		t.Fatal(err)
	}
	remembered(suggested)
	if left, _ := os.ReadDir(suggested); len(left) != 0 {
		t.Fatalf("choosing left %v in the folder", left)
	}

	// Refused, and the last choice stays: the home folder, all that holds it, a folder that is gone, a file.
	file := filepath.Join(home, "file")
	os.WriteFile(file, nil, 0o600)
	for _, dir := range []string{home, filepath.Dir(home), filepath.Join(home, "gone"), file} {
		if err := Use(dir); err == nil {
			t.Errorf("%s was taken", dir)
		}
	}
	remembered(suggested)

	other := filepath.Join(home, "..notes,  étude") // names that need care
	os.Mkdir(other, 0o700)
	if err := Use(other); err != nil {
		t.Fatal(err)
	}
	remembered(other)
	if err := Forget(); err != nil {
		t.Fatal(err)
	}
	remembered("")
	if err := Forget(); err != nil {
		t.Fatal("forgetting twice: ", err)
	}
}
