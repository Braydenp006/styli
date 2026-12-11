package activity

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestNewestFirstAndLimit(t *testing.T) {
	l := Open(t.TempDir())
	for i := 0; i < 5; i++ {
		l.Add(Device, fmt.Sprint("e", i))
	}
	got := l.Recent(3)
	if len(got) != 3 || got[0].Text != "e4" || got[2].Text != "e2" {
		t.Fatalf("got %+v", got)
	}
}

func TestNilLogDropsEvents(t *testing.T) {
	var l *Log
	l.Add(Maid, "x")
	if len(l.Recent(10)) != 0 {
		t.Fatal("nil log returned events")
	}
}

func TestSurvivesRestartAndDamagedLine(t *testing.T) {
	dir := t.TempDir()
	Open(dir).Add(Maid, "first")
	f, _ := os.OpenFile(filepath.Join(dir, "activity.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString("{not json\n")
	f.Close()
	l := Open(dir)
	l.Add(Maid, "second")
	got := l.Recent(10)
	if len(got) != 2 || got[0].Text != "second" || got[1].Text != "first" {
		t.Fatalf("got %+v", got)
	}
}

func TestTrimKeepsNewest(t *testing.T) {
	l := Open(t.TempDir())
	for i := 0; i < trimAt+10; i++ {
		l.Add(Maid, fmt.Sprint("e", i))
	}
	got := l.Recent(5000)
	if len(got) > trimAt || len(got) < keep {
		t.Fatalf("kept %d", len(got))
	}
	if got[0].Text != fmt.Sprint("e", trimAt+9) {
		t.Fatalf("newest is %q", got[0].Text)
	}
}

func TestConcurrentAdds(t *testing.T) {
	l := Open(t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); l.Add(Browser, "x") }()
	}
	wg.Wait()
	if n := len(l.Recent(100)); n != 50 {
		t.Fatalf("got %d events", n)
	}
}

// Asked again with nothing new, the feed answers from what it read; an event added in between is in the answer.
func TestRecentSeesEachNewEvent(t *testing.T) {
	l := Open(t.TempDir())
	for i := 0; i < 50; i++ {
		l.Add(Device, fmt.Sprint("e", i))
		if got := l.Recent(1); len(got) != 1 || got[0].Text != fmt.Sprint("e", i) {
			t.Fatalf("after e%d: %+v", i, got)
		}
	}
}
