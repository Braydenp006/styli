package aiqueue

import (
	"bytes"
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/paths"
	"styli/core/internal/speak"
	"styli/core/internal/vault"
)

// pickSpoken is the template to write words in: the one of ts the person chose, or, when that is "" or gone, the one the
// reader picks (picked is then true). Speech longer than a spoken note is a meeting, when ts has it.
func pickSpoken(ctx context.Context, askFn func(ctx context.Context, system, user string) (string, error), ts []speak.Template, words, template string) (t speak.Template, picked bool, err error) {
	if i := slices.IndexFunc(ts, func(t speak.Template) bool { return t.Name == template }); i >= 0 {
		return ts[i], false, nil
	}
	if len(words) > speak.MaxWords {
		return speak.Picked(ts, ""), true, nil
	}
	answer, err := askFn(ctx, promptFor("speakpick"), speak.PickAsk(ts, words))
	if err != nil {
		return speak.Template{}, false, err
	}
	return speak.Picked(ts, answer), true, nil
}

// WriteSpoken has a reader write what a person said as a note in the template t (pickSpoken). Speech too long for the
// reader comes back as it was said. askFn is a reader or an on-device runner, as in FillOutWith.
func WriteSpoken(ctx context.Context, askFn func(ctx context.Context, system, user string) (string, error), t speak.Template, words string, now time.Time) (note, used string, err error) {
	if len(words) > speak.MaxWords { // shortcut: not written up; split it as audire.Asks does if people speak this long
		return speak.Finish("", words, now), speak.Plain, nil
	}
	answer, err := askFn(ctx, promptFor("speak"), speak.WriteAsk(t, words, now))
	if err != nil {
		return "", "", err
	}
	return speak.Finish(answer, words, now), t.Name, nil
}

// TemplatesFolder holds the person's own templates: any note in it (DESIGN.md, Templates).
const TemplatesFolder = "Templates"

// maxOwn is how many of the person's own templates the reader picks from.
// shortcut: the first 15 by name, so the ask stays short enough for an on-device model; rank them if people have more
const maxOwn = 15

// SpeakTemplates is every template a spoken note can be written in: Styli's own, and the person's Markdown notes in the
// Templates folder, which replace one of Styli's of the same name. Those in kept, the notes kept from the AI, are left out.
func SpeakTemplates(v *vault.Vault, kept map[string]bool) ([]speak.Template, error) {
	gs, err := v.List()
	if err != nil {
		return nil, err
	}
	var own []speak.Template
	for _, g := range gs {
		if g.Note == nil || g.Dir != "" || path.Dir(g.Note.Path) != TemplatesFolder || kept[g.ID] {
			continue
		}
		b, _, err := v.ReadNote(g.ID)
		if err != nil {
			continue // not on this device yet
		}
		if t, ok := speak.Custom(strings.TrimSuffix(path.Base(g.Note.Path), path.Ext(g.Note.Path)), string(b)); ok {
			own = append(own, t)
		}
	}
	slices.SortFunc(own, func(a, b speak.Template) int { return strings.Compare(a.Name, b.Name) })
	own = own[:min(len(own), maxOwn)]
	for _, t := range speak.Templates() {
		if !slices.ContainsFunc(own, func(o speak.Template) bool { return strings.EqualFold(o.Name, t.Name) }) {
			own = append(own, t)
		}
	}
	return own, nil
}

// SpokenWords is what was said in the recording audio of note id, or with audio "" in all of its recordings, as one text.
func SpokenWords(v *vault.Vault, id, audio string) (string, error) {
	audios := []string{audio}
	if audio == "" {
		g, err := v.Get(id)
		if err != nil {
			return "", err
		}
		audios = nil
		for _, r := range audire.List(g) {
			if r.Transcript != "" {
				audios = append(audios, r.Audio)
			}
		}
	}
	var said []string
	for _, a := range audios {
		_, cues, err := audire.ReadTranscript(v, id, a)
		if err != nil {
			return "", err
		}
		for _, c := range cues {
			said = append(said, c.Text)
		}
	}
	return strings.TrimSpace(strings.Join(said, " ")), nil
}

// AddSpoken has a reader write words to go in the middle of a note, at place: rows for a table, items for a list, or a
// piece of text in whichever template fits. With no reader, or when it fails, it is the words as they were said, and err
// says why, so what was said is never lost.
func AddSpoken(ctx context.Context, askFn func(ctx context.Context, system, user string) (string, error), ts []speak.Template, words string, place speak.Place, now time.Time) (speak.Addition, error) {
	plain := speak.Addition{Text: speak.Finish("", words, now)}
	if askFn == nil {
		return plain, ErrNoReader
	}
	if t, ok := place.Template(); ok && len(words) <= speak.MaxWords {
		answer, err := askFn(ctx, promptFor("speak"), speak.WriteAsk(t, words, now))
		if err != nil {
			return plain, err
		}
		if a, ok := place.Read(answer, words, now); ok {
			return a, nil
		}
		return plain, nil
	}
	t, _, err := pickSpoken(ctx, askFn, slices.DeleteFunc(slices.Clone(ts), speak.Template.IsMeeting), words, "") // a meeting is a note's own
	if err != nil {
		return plain, err
	}
	note, used, err := WriteSpoken(ctx, askFn, t, words, now)
	if err != nil {
		return plain, err
	}
	if !place.Empty {
		note = speak.Inside(note, used)
	}
	return speak.Addition{Text: note}, nil
}

// Kind is what a recording can be written up as, for the apps to show: Example is the Markdown of a note written in it, and
// Own a template of the person's.
type Kind struct {
	Name    string `json:"name"`
	Example string `json:"example"`
	Own     bool   `json:"own"`
}

// Kinds is every kind a recording can be written up as, the person's own templates first.
func Kinds(v *vault.Vault) []Kind {
	ts, err := SpeakTemplates(v, nil)
	if err != nil {
		ts = speak.Templates()
	}
	now := time.Now()
	out := make([]Kind, len(ts))
	for i, t := range ts {
		out[i] = Kind{t.Name, strings.ReplaceAll(t.Text, "{{date}}", now.Format(time.DateOnly)), t.Spoken == ""}
		if !out[i].Own { // as it comes out, with its dates and totals
			out[i].Example = speak.Finish(out[i].Example, t.Spoken, now)
		}
	}
	return out
}

// MarkKind marks note id, which holds recordings, to be written up as kind ("" lets the reader pick) by the next FillOut.
// One the person edited is refused with ErrEdited unless force. undo puts the note back as it was, for when it can't be
// written up, unless it changed meanwhile.
func MarkKind(v *vault.Vault, id, kind string, force bool) (undo func() error, err error) {
	for attempt := 0; ; attempt++ {
		was, ver, err := v.ReadNote(id)
		if err != nil {
			return nil, err
		}
		sec, had := audire.FindSection(was)
		if had && sec.Edited() && !force {
			return nil, ErrEdited
		}
		next := audire.PutSpoken(was, "", kind, "", "", "")
		if had {
			next = audire.Retemplate(was, kind)
		}
		if _, err = v.WriteNote(id, next, ver); err == nil {
			return func() error {
				note, ver, err := v.ReadNote(id)
				if err != nil || !bytes.Equal(note, next) {
					return err
				}
				_, err = v.WriteNote(id, was, ver)
				return err
			}, nil
		}
		if !errors.Is(err, vault.ErrConflict) || attempt == 2 {
			return nil, err
		}
	}
}

// timeName is the name a recording's note is made with (audire.NewNote).
var timeName = regexp.MustCompile(`^[A-Z][a-z]{2} \d{1,2} \d{2}\.\d{2}( \d+)?$`)

// NameSpoken names a note still called after its time by the title of its write-up, with the day after it when another
// note has that name. A note the person named keeps its name, and so does a meeting, whose write-up has no title.
func NameSpoken(v *vault.Vault, id string) error {
	g, err := v.Get(id)
	if err != nil || g.Note == nil || g.Dir != "" {
		return err
	}
	note, _, err := v.ReadNote(id)
	if err != nil {
		return err
	}
	sec, _ := audire.FindSection(note)
	was := strings.TrimSuffix(path.Base(g.Note.Path), path.Ext(g.Note.Path))
	first, _, _ := strings.Cut(strings.TrimSpace(sec.Body), "\n")
	title, ok := strings.CutPrefix(first, "# ")
	if !ok || !sec.Spoken || !timeName.MatchString(was) || strings.Trim(title, " ?") == "" {
		return nil
	}
	title = paths.FileName(strings.NewReplacer("*", "", "`", "", "&lt;", "").Replace(title))
	day, _, _ := strings.Cut(was, ".")
	for _, name := range []string{title, title + " " + day[:strings.LastIndexByte(day, ' ')], title + " " + was} {
		if _, err = v.RenameNote(id, name); !errors.Is(err, vault.ErrExists) {
			break
		}
	}
	if errors.Is(err, vault.ErrExists) || errors.Is(err, vault.ErrBadPath) {
		return nil // it keeps its time for a name
	}
	return err
}
