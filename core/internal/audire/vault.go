package audire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"styli/core/internal/vault"
)

// The vault side of a recording: making its note, attaching its audio and transcript, and reading them back. Every
// file goes through the vault's own calls, so a recording syncs like any attached file.

var (
	// ErrNotebook: a handwritten notebook's recordings live in its audio/ folder, which comes with the tablet apps.
	ErrNotebook = errors.New("audire: recordings into a notebook are not supported yet")
	// ErrNoRecording: the note has no recording of that name.
	ErrNoRecording = errors.New("audire: no such recording")
	// ErrNoTranscript: the recording has not been transcribed yet.
	ErrNoTranscript = errors.New("audire: the recording has no transcript yet")
)

// MaxAudio is the largest audio file taken: what one attached file may be.
const MaxAudio = 2 << 30

// NewNote makes a recording's note in Folder, named by the minute ("Dec 13 14.02"), with " 2", " 3"… if the name is
// taken. content may be empty.
func NewNote(v *vault.Vault, now time.Time, content []byte) (vault.Group, error) {
	return NewNoteIn(v, Folder, now, content)
}

// NewNoteIn is NewNote in dir, Folder ("" too) or a folder inside it. ErrBadFolder if it is elsewhere.
func NewNoteIn(v *vault.Vault, dir string, now time.Time, content []byte) (vault.Group, error) {
	if dir == "" {
		dir = Folder
	}
	if dir != Folder && !strings.HasPrefix(dir, Folder+"/") {
		return vault.Group{}, ErrBadFolder
	}
	base := NoteName(now)
	for n := 1; n < 100; n++ {
		name := base
		if n > 1 {
			name += " " + strconv.Itoa(n)
		}
		g, err := v.CreateNote(dir+"/"+name+".md", content)
		if errors.Is(err, vault.ErrExists) {
			continue
		}
		return g, err
	}
	return vault.Group{}, vault.ErrExists
}

func typedNote(v *vault.Vault, id string) (vault.Group, error) {
	g, err := v.Get(id)
	if err != nil {
		return g, err
	}
	if g.Dir != "" {
		return g, ErrNotebook
	}
	if g.Note == nil {
		return g, vault.ErrNoNote
	}
	return g, nil
}

// AddAudio attaches a new recording's audio (an .opus) to note id, named after the note ("N.opus", then "N 2.opus"…).
// It answers the audio file's name.
func AddAudio(v *vault.Vault, id string, r io.Reader) (string, error) {
	return AddAudioNamed(v, id, "", r)
}

// AddAudioNamed is AddAudio trying the name want first (an .opus name chosen when the recording started, which the
// note's Mark links already use), and the next free name if want is empty or taken.
func AddAudioNamed(v *vault.Vault, id, want string, r io.Reader) (string, error) {
	g, err := typedNote(v, id)
	if err != nil {
		return "", err
	}
	noteBase := strings.TrimSuffix(path.Base(g.Note.Path), path.Ext(g.Note.Path))
	var taken []string
	for _, f := range g.Files {
		taken = append(taken, f.Path)
	}
	if want != "" && (!IsAudio(want) || want != path.Base(want) || fileIndex(g, want) >= 0 || fileIndex(g, TranscriptName(want)) >= 0) {
		want = ""
	}
	// Other files in the folder may hold the name too (another note's); the vault refuses those with ErrExists.
	for i := 0; i < 50; i++ {
		name := want
		if name == "" {
			name = NextAudioName(noteBase, taken)
		} else {
			want = ""
		}
		_, err := v.AddFile(id, name, io.LimitReader(r, MaxAudio))
		if errors.Is(err, vault.ErrExists) {
			taken = append(taken, name)
			continue
		}
		return name, err
	}
	return "", vault.ErrExists
}

// fileIndex is the position of the attached file called name (its last part) in g, or -1.
func fileIndex(g vault.Group, name string) int {
	for i, f := range g.Files {
		if path.Base(f.Path) == name {
			return i
		}
	}
	return -1
}

// List is a note's recordings.
func List(g vault.Group) []Recording {
	var names []string
	for _, f := range g.Files {
		names = append(names, f.Path)
	}
	return Recordings(names)
}

// PutTranscript writes the transcript of the recording audio of note id: a new file the first time, a new version
// after (the old one kept for recovery, like a replaced PDF).
func PutTranscript(v *vault.Vault, id, audio string, vtt []byte) error {
	if !IsAudio(audio) || strings.Contains(audio, "/") {
		return ErrNoRecording
	}
	if _, err := ParseVTT(vtt); err != nil {
		return err
	}
	name := TranscriptName(audio)
	for attempt := 0; attempt < 3; attempt++ {
		g, err := typedNote(v, id)
		if err != nil {
			return err
		}
		if fileIndex(g, audio) < 0 && fileIndex(g, name) < 0 {
			return ErrNoRecording
		}
		i := fileIndex(g, name)
		if i < 0 {
			_, err = v.AddFile(id, name, bytes.NewReader(vtt))
			return err
		}
		s := sha256.Sum256(vtt)
		hash := hex.EncodeToString(s[:])
		if g.Files[i].Version == hash {
			return nil
		}
		if err := v.StageBlob(hash, bytes.NewReader(vtt), MaxTranscript); err != nil {
			return err
		}
		want := g
		want.Files = append([]vault.File{}, g.Files...)
		want.Files[i].Version = hash
		if _, err = v.ApplyKeeping(id, g.Rev, want); !errors.Is(err, vault.ErrConflict) {
			return err
		}
	}
	return vault.ErrConflict
}

// ReadTranscript reads the transcript of the recording audio of note id, raw and as cues.
func ReadTranscript(v *vault.Vault, id, audio string) ([]byte, []Cue, error) {
	g, err := v.Get(id)
	if err != nil {
		return nil, nil, err
	}
	i := fileIndex(g, TranscriptName(audio))
	if i < 0 {
		if fileIndex(g, audio) < 0 {
			return nil, nil, ErrNoRecording
		}
		return nil, nil, ErrNoTranscript
	}
	f, _, err := v.OpenFile(id, i)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxTranscript+1))
	if err != nil {
		return nil, nil, err
	}
	cues, err := ParseVTT(b)
	return b, cues, err
}

// AudioLength is how long the recording audio of note id plays, or 0 if its audio is not on this device.
func AudioLength(v *vault.Vault, g vault.Group, audio string) time.Duration {
	i := fileIndex(g, audio)
	if i < 0 {
		return 0
	}
	f, _, err := v.OpenFile(g.ID, i)
	if err != nil {
		return 0
	}
	defer f.Close()
	d, _ := Duration(f)
	return d
}

// SetNoteNames writes the speakers' names of the recording audio into note id, over the text as it is now.
func SetNoteNames(v *vault.Vault, id, audio string, names Names) error {
	for attempt := 0; attempt < 3; attempt++ {
		if _, err := typedNote(v, id); err != nil {
			return err
		}
		b, ver, err := v.ReadNote(id)
		if err != nil {
			return err
		}
		next := SetNames(b, audio, names)
		if bytes.Equal(next, b) {
			return nil
		}
		if _, err = v.WriteNote(id, next, ver); !errors.Is(err, vault.ErrConflict) {
			return err
		}
	}
	return vault.ErrConflict
}
