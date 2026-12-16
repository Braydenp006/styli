package background

import "testing"

func TestRunCommandQuotesPaths(t *testing.T) {
	got, err := RunCommand(`C:\Program Files\Styli\styli-desktop.exe`, `C:\Users\b\My "notes"`)
	if err != nil {
		t.Fatal(err)
	}
	want := `"C:\Program Files\Styli\styli-desktop.exe" --vault "C:\Users\b\My \"notes\"" --hidden`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if _, err := RunCommand(`styli.exe`, `C:\notes`); err == nil {
		t.Fatal("a relative program path was accepted")
	}
}

// The real registry, under a value only this test uses.
func TestRunValueOnAndOff(t *testing.T) {
	r := &runValue{exe: `C:\x\styli-desktop.exe`, vault: `C:\styli-test-` + t.Name()}
	t.Cleanup(func() { r.Disable() })
	if r.Enabled() {
		t.Fatal("on before Enable")
	}
	if err := r.Enable(); err != nil || !r.Enabled() {
		t.Fatalf("Enable: %v, on %v", err, r.Enabled())
	}
	if err := r.Disable(); err != nil || r.Enabled() {
		t.Fatalf("Disable: %v, on %v", err, r.Enabled())
	}
	if err := r.Disable(); err != nil {
		t.Fatalf("Disable twice: %v", err)
	}
}
