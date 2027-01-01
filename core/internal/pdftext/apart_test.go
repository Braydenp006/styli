package pdftext

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test program stands in for Styli: started again, it reads a PDF. Every test in this package reads apart that way;
// TestReadHereAndApartAgree covers the other.
func TestMain(m *testing.M) {
	if n, err := strconv.ParseUint(os.Getenv("STYLI_TEST_PDF_MEMORY"), 10, 64); err == nil {
		apartMemory = n
	}
	Main()
	os.Exit(m.Run())
}

func TestReadHereAndApartAgree(t *testing.T) {
	data := makePDF([]string{"Alpha beta"}, []string{"Gamma delta"})
	here, err := openHere(data)
	if err != nil {
		t.Fatal(err)
	}
	away, err := Open(data)
	if err != nil || away.apart == nil {
		t.Fatalf("not read apart: %v", err)
	}
	defer away.Close()
	for _, n := range []int{2, 1, 9, 2} {
		a, errA := here.Page(n)
		b, errB := away.Page(n)
		if a != b || fmt.Sprint(errA) != fmt.Sprint(errB) {
			t.Errorf("page %d: %q %v here, %q %v apart", n, a, errA, b, errB)
		}
	}
	if _, err := Open([]byte("%PDF-1.4\ntrailer <</Size 99999999999>>")); !errors.Is(err, ErrTooBig) {
		t.Errorf("an error did not keep its kind: %v", err)
	}
}

// bomb is a small PDF with a page that unpacks to mb megabytes of text.
func bomb(mb int) []byte {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte("BT /F1 12 Tf "))
	part := []byte("(" + strings.Repeat("a", 1<<10-5) + ")Tj ")
	for range mb << 10 {
		w.Write(part)
	}
	w.Write([]byte("ET"))
	w.Close()
	var b bytes.Buffer
	var at []int
	obj := func(s string) {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(at), s)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<</Type/Catalog/Pages 2 0 R>>")
	obj("<</Type/Pages/Kids[3 0 R]/Count 1>>")
	obj("<</Type/Page/Parent 2 0 R/MediaBox[0 0 100 100]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>")
	obj(fmt.Sprintf("<</Filter/FlateDecode/Length %d>>\nstream\n%s\nendstream", z.Len(), z.String()))
	obj("<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, o := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF", len(at)+1, xref)
	return b.Bytes()
}

// A PDF that would take all memory ends the process that reads it, not Styli, and is an error like any other.
func TestAPDFThatTakesTooMuchMemoryIsStopped(t *testing.T) {
	if text, err := Page(bomb(1), 1); err != nil || !strings.HasPrefix(text, "aaaa") {
		t.Fatalf("a large page: %.20q %v", text, err)
	}
	t.Setenv("STYLI_TEST_PDF_MEMORY", "100000000")
	data := bomb(400)
	if len(data) > 2<<20 {
		t.Fatalf("the test's PDF is %d bytes", len(data))
	}
	d, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Page(1); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("read a page over the limit: %v", err)
	}
	if code := func() int { d.apart.cmd.Wait(); return d.apart.cmd.ProcessState.ExitCode() }(); code != 3 {
		t.Fatalf("it ended with %d, not for its memory", code)
	}
	if _, err := d.Page(1); err == nil {
		t.Fatal("a page from a process that has ended")
	}
}

func TestAPDFThatTakesTooLongIsStopped(t *testing.T) {
	d, err := Open(bomb(400))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	old := apartTimeout
	apartTimeout = 50 * time.Millisecond
	t.Cleanup(func() { apartTimeout = old })
	start := time.Now()
	if _, err := d.Page(1); err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
}
