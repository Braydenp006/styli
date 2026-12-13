// Package recorder records and transcribes Audire recordings on a computer (DESIGN.md, Audire; the plan's "Transcription
// on each device" and "Recording calls on computers"). The core stays free of cgo, so the sound is captured, written
// and transcribed by two programs that ship beside the app (core/desktop/audio): styli-audio, which records the
// microphone and the computer's sound and writes and reads Ogg Opus, and whisper.cpp's whisper-cli. Only the desktop
// app's own window can reach it (see web.Deps.Recorder).
package recorder

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Tools are the programs found on this computer; "" where one is missing.
type Tools struct {
	Audio   string `json:"audio"` // styli-audio: records, and writes and reads the audio files
	Whisper string `json:"whisper"`
	Model   string `json:"model"` // the speech model file, if set and there
}

// find looks for a program: the path the person set, then beside the app, then on the PATH (a build run from the
// source tree).
func (r *Recorder) find(set string, name string) string {
	if set != "" {
		if fi, err := os.Stat(set); err == nil && !fi.IsDir() {
			return set
		}
		return ""
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if runtime.GOOS == "windows" {
			p += ".exe"
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	if p, err := r.o.LookPath(name); err == nil {
		return p
	}
	return ""
}

func (r *Recorder) tools() Tools {
	d := r.o.Settings.Device()
	t := Tools{Audio: r.find("", "styli-audio"), Whisper: r.find(d.WhisperPath, "whisper-cli")}
	if d.SpeechModel != "" {
		if fi, err := os.Stat(d.SpeechModel); err == nil && !fi.IsDir() {
			t.Model = d.SpeechModel
		}
	}
	return t
}

// callAudio says whether this computer's sound can be recorded: PulseAudio or PipeWire's monitor on Linux, WASAPI
// loopback on Windows. macOS comes later (its own capture APIs).
func callAudio() bool { return runtime.GOOS == "linux" || runtime.GOOS == "windows" }

// captureArgs is the command that writes one source as raw 16 kHz, 16-bit mono to its output: the microphone, or with
// system what goes to the speakers or headphones.
func captureArgs(system bool) []string {
	if system {
		return []string{"record", "--system"}
	}
	return []string{"record"}
}

func newCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.Stdin = nil
	return c
}
