package recorder

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"styli/core/internal/audire"
)

// encode makes the Ogg Opus file that syncs (mono, 20 kbit/s, about 9 MB an hour) from the raw sources, mixed into one.
func encode(ctx context.Context, audio, out string, raws ...string) error {
	return run(ctx, audio, append([]string{"encode", out}, raws...)...)
}

// decode makes a 16 kHz mono WAV from a recording, to transcribe it again on this computer.
func decode(ctx context.Context, audio, in, out string) error {
	return run(ctx, audio, "decode", in, out)
}

func run(ctx context.Context, name string, args ...string) error {
	c := newCmd(name, args...)
	var errs tail
	c.Stderr = &errs
	if err := c.Start(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { c.Process.Kill() })
	defer stop()
	if err := c.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New(errs.last())
	}
	return nil
}

// toWAV writes raw 16 kHz, 16-bit mono with a WAV header, which whisper.cpp reads.
func toWAV(raw, out string) error {
	in, err := os.Open(raw)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	n := uint32(fi.Size() &^ 1)
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], 36+n)
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 1)
	binary.LittleEndian.PutUint32(h[24:], sampleRate)
	binary.LittleEndian.PutUint32(h[28:], bytesPerSec)
	binary.LittleEndian.PutUint16(h[32:], 2)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], n)
	w := bufio.NewWriter(f)
	w.Write(h)
	_, err = io.CopyN(w, in, int64(n))
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

var progressRe = regexp.MustCompile(`progress\s*=\s*(\d+)%`)

// transcribe runs whisper-cli on a WAV and reads its WebVTT. progress is told how far it is, 0 to 100.
func transcribe(ctx context.Context, t Tools, wav string, progress func(int)) ([]audire.Cue, error) {
	if t.Whisper == "" || t.Model == "" {
		return nil, ErrNoSpeech
	}
	base := strings.TrimSuffix(wav, filepath.Ext(wav))
	threads := runtime.NumCPU()
	if threads > 8 {
		threads = 8
	}
	c := newCmd(t.Whisper, "-m", t.Model, "-f", wav, "-ovtt", "-of", base, "-l", "auto", "-pp", "-t", strconv.Itoa(threads))
	errOut, err := c.StderrPipe()
	if err != nil {
		return nil, err
	}
	c.Stdout = io.Discard
	if err := c.Start(); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { c.Process.Kill() })
	defer stop()
	var errs tail
	sc := bufio.NewScanner(errOut)
	for sc.Scan() {
		line := sc.Text()
		errs.Write([]byte(line + "\n"))
		if m := progressRe.FindStringSubmatch(line); m != nil && progress != nil {
			if p, err := strconv.Atoi(m[1]); err == nil {
				progress(p)
			}
		}
	}
	if err := c.Wait(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("whisper: %s", strings.TrimSpace(errs.String()))
	}
	b, err := os.ReadFile(base + ".vtt")
	if err != nil {
		return nil, errors.New("whisper wrote no transcript")
	}
	cues, err := audire.ParseVTT(b)
	if err != nil {
		return nil, err
	}
	out := cues[:0]
	for _, c := range cues {
		if said(c.Text) {
			out = append(out, c)
		}
	}
	return out, nil
}

// said drops whisper's markers for silence and sounds ("[BLANK_AUDIO]", "(music)").
func said(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	if (strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")) || (strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")")) {
		return strings.ContainsAny(t[1:len(t)-1], ".,!?") // a bracketed sentence is speech; a bracketed word is a marker
	}
	return true
}

// merge puts the sources' lines in time order, each marked with its speaker: on a call, the microphone is You and the
// computer's sound is Speaker 1 (the design's "Who spoke"; splitting the others needs diarization, a later step).
func merge(sources [][]audire.Cue, speakers []string) []audire.Cue {
	var all []audire.Cue
	for i, cs := range sources {
		for _, c := range cs {
			c.Speaker = speakers[i]
			all = append(all, c)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Start < all[j].Start })
	return audire.DropEcho(all)
}
