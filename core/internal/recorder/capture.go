package recorder

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const (
	sampleRate  = 16000
	bytesPerSec = sampleRate * 2
)

// source is one capture program writing into a raw file: the microphone, or the computer's sound. While paused its
// sound is dropped, so the file's length is the recording's own time.
type source struct {
	cmd     *cmdHandle
	f       *os.File
	written atomic.Int64
	level   atomic.Uint32 // float32 bits, 0 to 1
	exited  atomic.Bool   // the program has stopped
	done    chan error
}

// startSource starts the program and copies what it writes into path, appending (a recording picked up after a crash
// keeps what it had).
func startSource(t Tools, system bool, path string, paused *atomic.Bool) (*source, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	cmd := newCmd(t.Audio, captureArgs(system)...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		f.Close()
		return nil, err
	}
	var errs tail
	cmd.Stderr = &errs
	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, err
	}
	s := &source{cmd: &cmdHandle{Cmd: cmd}, f: f, done: make(chan error, 1)}
	s.written.Store(fi.Size() &^ 1)
	go func() {
		err := s.copy(bufio.NewReaderSize(out, 64<<10), paused)
		werr := cmd.Wait()
		s.exited.Store(true)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil && werr != nil && !s.cmd.stopped.Load() {
			err = errors.New(errs.last())
		}
		s.done <- err
	}()
	// A microphone that can't be opened stops the program at once: say so now, not as an empty recording.
	select {
	case err := <-s.done:
		if err == nil {
			err = errors.New("the recording program stopped at once")
		}
		return nil, captureError(err)
	case <-time.After(startWait):
	}
	return s, nil
}

// startWait is how long Start waits for the recording program to fail before taking it as recording.
var startWait = 700 * time.Millisecond

// CaptureError is why the sound couldn't be recorded, in styli-audio's own words ("can't open the microphone").
type CaptureError struct{ Words string }

func (e *CaptureError) Error() string { return e.Words }

// captureError takes the words out of styli-audio's "styli-audio: CODE: words".
func captureError(err error) error {
	line := err.Error()
	if rest, ok := strings.CutPrefix(line, "styli-audio: "); ok {
		if _, words, ok := strings.Cut(rest, ": "); ok {
			return &CaptureError{Words: words}
		}
	}
	return &CaptureError{Words: line}
}

// copy reads 100 ms at a time, keeping the level for the meter, and writes it unless paused. It syncs every few seconds,
// so a power cut loses at most that.
func (s *source) copy(r io.Reader, paused *atomic.Bool) error {
	buf := make([]byte, bytesPerSec/10)
	last := time.Now()
	for {
		n, err := io.ReadFull(r, buf)
		if n > 0 {
			chunk := buf[:n&^1]
			s.level.Store(math.Float32bits(level(chunk)))
			if !paused.Load() {
				if _, werr := s.f.Write(chunk); werr != nil {
					return werr
				}
				s.written.Add(int64(len(chunk)))
			}
			if time.Since(last) > 3*time.Second {
				s.f.Sync()
				last = time.Now()
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return s.f.Sync()
		}
		if err != nil {
			return err
		}
	}
}

// level is how loud a chunk is, 0 to 1, from its RMS on a rough decibel scale the meter can show.
func level(pcm []byte) float32 {
	if len(pcm) < 2 {
		return 0
	}
	var sum float64
	for i := 0; i+1 < len(pcm); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i:]))) / 32768
		sum += v * v
	}
	rms := math.Sqrt(sum / float64(len(pcm)/2))
	if rms < 1e-5 {
		return 0
	}
	db := 20 * math.Log10(rms) // -100 to 0
	return float32(math.Max(0, math.Min(1, (db+60)/60)))
}

// stop asks the program to stop and waits for what it wrote to be in the file.
func (s *source) stop() error {
	s.cmd.stop()
	select {
	case err := <-s.done:
		return err
	case <-time.After(10 * time.Second):
		s.cmd.kill()
		return <-s.done
	}
}

// tail keeps the end of a program's error output, to say why it stopped.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 2000 {
		t.b = t.b[len(t.b)-2000:]
	}
	return len(p), nil
}

// last is the program's own last line: styli-audio's "styli-audio: CODE: words", after anything the sound system
// printed before it.
func (t *tail) last() string {
	lines := strings.Split(strings.TrimSpace(string(t.b)), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		return l
	}
	return t.String()
}

func (t *tail) String() string {
	if len(t.b) == 0 {
		return "the program stopped"
	}
	return string(t.b)
}
