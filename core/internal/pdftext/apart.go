package pdftext

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"runtime/metrics"
	"time"
)

// A PDF can come from anyone, and one made to can use up the memory in ways tooBig can't see, which ends a Go program
// with no way back. So a computer reads PDFs apart: Styli starts itself a second time, as a process that only reads the
// one PDF it is handed and ends itself when it uses too much memory. On a phone or tablet an app can't do that, and
// the PDF is read in the app, with the checks in this package.

const apartArg = "--read-pdf-apart" // how Styli starts itself for it; not for people

var (
	apart        = false // whether this program can be started again to read a PDF
	apartMemory  = uint64(1 << 30)
	apartTimeout = time.Minute // for opening a PDF, and for each page
)

// Main makes this program able to read PDFs apart. A program calls it first thing in main: in a process that was
// started to read one, it does that and never returns.
func Main() {
	if len(os.Args) == 2 && os.Args[1] == apartArg {
		os.Exit(serve(os.Stdin, os.Stdout))
	}
	apart = true
}

type answer struct {
	Text string `json:"text,omitempty"`
	Err  string `json:"err,omitempty"`
	Kind string `json:"kind,omitempty"` // "encrypted" or "toobig"
}

func answerOf(text string, err error) answer {
	a := answer{Text: text}
	if err != nil {
		a.Err = err.Error()
	}
	switch {
	case errors.Is(err, ErrEncrypted):
		a.Kind = "encrypted"
	case errors.Is(err, ErrTooBig):
		a.Kind = "toobig"
	}
	return a
}

func (a answer) error() error {
	switch {
	case a.Kind == "encrypted":
		return ErrEncrypted
	case a.Kind == "toobig":
		return ErrTooBig
	case a.Err != "":
		return errors.New(a.Err)
	}
	return nil
}

// serve is the process that reads: it takes the PDF, its length first, answers whether it opened, and then answers each
// page number with its text, until its input ends.
func serve(in io.Reader, out io.Writer) int {
	go watchMemory()
	debug.SetMaxStack(64 << 20)
	r, enc := bufio.NewReader(in), json.NewEncoder(out)
	var size uint64
	if binary.Read(r, binary.LittleEndian, &size) != nil || size > apartMemory/2 {
		return 2
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return 2
	}
	d, err := openHere(data)
	if enc.Encode(answerOf("", err)) != nil || err != nil {
		return 1
	}
	for {
		var n int32
		if binary.Read(r, binary.LittleEndian, &n) != nil {
			return 0
		}
		if enc.Encode(answerOf(d.Page(int(n)))) != nil {
			return 1
		}
	}
}

// watchMemory ends the process once it holds more memory than one PDF may take.
func watchMemory() {
	s := []metrics.Sample{{Name: "/memory/classes/total:bytes"}}
	for {
		metrics.Read(s)
		if s[0].Value.Uint64() > apartMemory {
			os.Exit(3)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// process is a PDF opened apart.
type process struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *json.Decoder
}

func openApart(data []byte) (*Doc, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, apartArg)
	hide(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting the PDF reader: %w", err)
	}
	p := &process{cmd, in, json.NewDecoder(io.LimitReader(out, 1<<30))}
	if _, err := p.ask(func() error {
		if err := binary.Write(in, binary.LittleEndian, uint64(len(data))); err != nil {
			return err
		}
		_, err := in.Write(data)
		return err
	}); err != nil {
		p.close()
		return nil, err
	}
	return &Doc{apart: p}, nil
}

// ask sends something and takes the answer, in apartTimeout.
func (p *process) ask(send func() error) (string, error) {
	t := time.AfterFunc(apartTimeout, func() { p.cmd.Process.Kill() })
	defer t.Stop()
	sent := send()
	var a answer
	if err := p.out.Decode(&a); err != nil { // it ended: out of memory, out of time or a crash
		return "", fmt.Errorf("malformed PDF: reading it was stopped (%w)", errors.Join(sent, err))
	}
	return a.Text, a.error()
}

func (p *process) page(n int) (string, error) {
	return p.ask(func() error { return binary.Write(p.in, binary.LittleEndian, int32(n)) })
}

func (p *process) close() {
	p.in.Close()
	p.cmd.Process.Kill()
	p.cmd.Wait()
}
