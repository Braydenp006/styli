package mobile

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"styli/core/internal/speak"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// sayer is a reader that gives these answers in turn, and "" after them.
func sayer(t *testing.T, answers ...string) (string, *int) {
	n := new(int)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := ""
		if *n < len(answers) {
			a = answers[*n]
		}
		*n++
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": a}}}})
	}))
	t.Cleanup(s.Close)
	return s.URL, n
}

// spoken is a new note with a recording of these words in it.
func spoken(t *testing.T, c *Core, words string) (id, audio string) {
	t.Helper()
	id, err := c.NewRecording("", "")
	if err != nil {
		t.Fatal(err)
	}
	return id, saidIn(t, c, id, words)
}

func saidIn(t *testing.T, c *Core, id, words string) string {
	t.Helper()
	audio, err := c.AddRecordingFile(id, fakeOpus(t, 5))
	if err != nil {
		t.Fatal(err)
	}
	cues, _ := json.Marshal([]map[string]any{{"start_ms": 0, "end_ms": 4000, "text": words}})
	if err := c.PutWords(id, audio, string(cues), ""); err != nil {
		t.Fatal(err)
	}
	return audio
}

func noteOf(t *testing.T, c *Core, id string) (path, text string) {
	t.Helper()
	g, err := c.v.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := c.v.ReadNote(id)
	if err != nil {
		t.Fatal(err)
	}
	return g.Note.Path, string(b)
}

func TestASpokenNoteIsWrittenUpNamedAndSwitched(t *testing.T) {
	c, _ := pathTablet(t, map[string]string{"Templates/Visit.md": "# {{title}}\n\n## Seen\n"})
	url, n := sayer(t, "Shopping or packing list", "# Groceries\n\n- [ ] Milk", "# Farm visit\n\n## Seen\n- Milk", "# Kept\n\nx")
	c.SetAudireReader(true, url, "chat")
	c.SetAudireTapOnly(true) // a spoken note is written up all the same: they asked for it by speaking
	id, audio := spoken(t, c, "buy milk")
	if *n != 0 {
		t.Fatal("filled out as a meeting")
	}
	if err := c.WriteSpoken(id, audio, "", false); err != nil {
		t.Fatal(err)
	}
	p, text := noteOf(t, c, id)
	if p != "Audire/Groceries.md" || !strings.Contains(text, "as=Shopping+or+packing+list") || !strings.HasSuffix(text, "# Groceries\n\n- [ ] Milk\n") {
		t.Fatalf("%s\n%s", p, text)
	}

	if js := c.SpeakTemplatesJSON(); !strings.HasPrefix(js, `[{"name":"Visit",`) {
		t.Fatal(js)
	}
	if err := c.WriteSpoken(id, "", "Visit", false); err != nil { // switched, from the same words
		t.Fatal(err)
	}
	p, text = noteOf(t, c, id)
	if p != "Audire/Groceries.md" || strings.Contains(text, "[ ] Milk") || !strings.HasSuffix(text, "## Seen\n- Milk\n") || strings.Count(text, "styli:audire") != 1 {
		t.Fatalf("%s\n%s", p, text)
	}

	_, ver, _ := c.v.ReadNote(id)
	if _, err := c.v.WriteNote(id, []byte(text+"- And a goat\n"), ver); err != nil {
		t.Fatal(err)
	}
	if err := c.WriteSpoken(id, "", "Idea", false); err == nil || !strings.Contains(err.Error(), "edited") || *n != 3 {
		t.Fatal("their changes were written over", err, *n)
	}
	if err := c.WriteSpoken(id, "", "Idea", true); err != nil {
		t.Fatal(err)
	}
	if _, text = noteOf(t, c, id); !strings.HasSuffix(text, "# Kept\n\nx\n") {
		t.Fatal(text)
	}
}

// A recording made with a plain tap is written up in what fits it, and any recording can be switched, meetings too.
func TestARecordingIsWrittenUpAsWhatItIs(t *testing.T) {
	c, _ := pathTablet(t, nil)
	url, n := sayer(t, "Hours", "# Smith job\n\nx", "### Summary\nBudget.", "# Budget\n\n- y")
	c.SetAudireReader(true, url, "chat")
	c.SetAudireTapOnly(true)
	id, _ := spoken(t, c, "eight to four at Smith")
	if err := c.FillOut(id, false); err != nil {
		t.Fatal(err)
	}
	section := func(want string) {
		t.Helper()
		if js, err := c.RecordingsJSON(id); err != nil || !strings.Contains(js, want) {
			t.Fatal(js, err)
		}
	}
	if p, text := noteOf(t, c, id); p != "Audire/Smith job.md" || !strings.HasSuffix(text, "# Smith job\n\nx\n") {
		t.Fatalf("%s\n%s", p, text)
	}
	section(`"spoken":true,"as":"Hours","best":"Hours"`)
	if err := c.WriteSpoken(id, "", "Meeting", false); err != nil {
		t.Fatal(err)
	}
	section(`"spoken":false,"as":"","best":"Hours"`)
	if err := c.WriteSpoken(id, "", "Idea", false); err != nil {
		t.Fatal(err)
	}
	section(`"spoken":true,"as":"Idea","best":"Hours"`)
	_, was := noteOf(t, c, id)
	c.SetAudireReader(true, "", "")
	if err := c.WriteSpoken(id, "", "Meeting", false); err == nil {
		t.Fatal("written with no reader")
	}
	if _, text := noteOf(t, c, id); text != was || *n != 4 {
		t.Fatalf("a write-up that failed changed the note (%d asks):\n%s", *n, text)
	}

	url, n = sayer(t, "### Summary\nBudget.") // typed beside it: notes of a meeting, so nothing is asked but that
	c.SetAudireReader(true, url, "chat")
	id, _ = spoken(t, c, "eight to four at Smith")
	_, ver, _ := c.v.ReadNote(id)
	if _, err := c.v.WriteNote(id, []byte("Budget?\n"), ver); err != nil {
		t.Fatal(err)
	}
	if err := c.FillOut(id, false); err != nil || *n != 1 {
		t.Fatal(err, *n)
	}
	section(`"spoken":false`)

	url, _ = sayer(t, "# Idea\n\nx") // a kind chosen before speaking: written up by itself, though they fill out when they tap
	c.SetAudireReader(true, url, "chat")
	if id, err := c.NewRecording("Idea", ""); err != nil {
		t.Fatal(err)
	} else if audio, err := c.AddRecordingFile(id, fakeOpus(t, 5)); err != nil {
		t.Fatal(err)
	} else if started, err := c.PutTranscriptCues(id, audio, `[{"start_ms":0,"end_ms":4000,"text":"a boat"}]`, "", ""); err != nil || !started {
		t.Fatal(started, err)
	}

	var kinds []struct{ Name, Example string }
	if err := json.Unmarshal([]byte(c.SpeakTemplatesJSON()), &kinds); err != nil {
		t.Fatal(err)
	}
	for _, k := range kinds {
		if k.Example == "" || strings.Contains(k.Example, "{{") || k.Name == "Hours" && !strings.Contains(k.Example, "**Total: 11 hours**") {
			t.Errorf("%s: %s", k.Name, k.Example)
		}
	}
}

func TestSpokenWordsAreKeptWithNoReader(t *testing.T) {
	c, _ := pathTablet(t, nil)
	c.SetAudireReader(true, "", "")
	id, audio := spoken(t, c, "buy <b>milk")
	if err := c.WriteSpoken(id, audio, "Hours", false); err == nil || !strings.Contains(err.Error(), "Settings") {
		t.Fatal(err)
	}
	p, text := noteOf(t, c, id)
	if !strings.HasPrefix(p, "Audire/") || !strings.HasSuffix(text, "-->\nbuy &lt;b>milk\n") {
		t.Fatalf("%s\n%s", p, text)
	}
	js, err := c.RecordingsJSON(id)
	if err != nil || !strings.Contains(js, `"spoken":true,"as":"Hours","best":"","plain":true`) {
		t.Fatal(js, err)
	}
	url, _ := sayer(t, "# Late\n\nMilk")
	c.SetAudireReader(true, url, "chat")
	if err := c.WriteSpoken(id, "", "Hours", false); err != nil { // the words can be written up once there is a reader
		t.Fatal(err)
	}
	if p, text = noteOf(t, c, id); p != "Audire/Late.md" || !strings.HasSuffix(text, "# Late\n\nMilk\n") {
		t.Fatalf("%s\n%s", p, text)
	}
}

func TestSpeakingIntoAnOpenNote(t *testing.T) {
	c, _ := pathTablet(t, map[string]string{"Work.md": "# Work\n\nMine.\n"})
	url, _ := sayer(t, "| Date | Start | End | Break | Job |\n|--|--|--|--|--|\n| 2026-01-05 | 8:00 AM | 4:00 PM | 0 | Shop |")
	c.SetAudireReader(true, url, "chat")
	id := idOf(t, c, "Work.md")
	audio := saidIn(t, c, id, "Monday eight to four at the shop")
	js, err := c.AddSpoken(id, `{"head":"| Date | Start | End | Break | Job | Total |"}`, audio)
	var add speak.Addition
	if err != nil || json.Unmarshal([]byte(js), &add) != nil || len(add.Rows) != 1 || !strings.HasSuffix(add.Rows[0], "| Shop | 8 |") || add.Why != "" {
		t.Fatal(js, err)
	}
	if _, text := noteOf(t, c, id); text != "# Work\n\nMine.\n" {
		t.Fatalf("the note was changed behind the editor:\n%s", text)
	}
	if err := c.AppendSpoken(id, add.Text); err != nil {
		t.Fatal(err)
	}
	if _, text := noteOf(t, c, id); !strings.HasPrefix(text, "# Work\n\nMine.\n\n| Date |") {
		t.Fatal(text)
	}
	for _, server := range []bool{true, false} { // no reader here, and no atrium
		c.SetAudireReader(server, "", "")
		if js, err = c.AddSpoken(id, `{}`, audio); err != nil || !strings.Contains(js, "Monday eight to four at the shop") || !strings.Contains(js, `"why":"`) {
			t.Fatal(js, err)
		}
	}
	if got := AddTableRows("| A |\n|---|\n| 1 |", `["| 2 |"]`); got != "| A |\n|---|\n| 1 |\n| 2 |" {
		t.Fatalf("%q", got)
	}
}

func TestTheAtriumWritesASpokenNoteUp(t *testing.T) {
	url, _ := sayer(t, "# Groceries\n\n- [ ] Milk")
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) { d.Audire = boundFiller{atriumFiller{url}, v} }
	t.Cleanup(func() { atriumMore = nil })
	_, c, _ := pairedTablet(t, nil)
	id, audio := spoken(t, c, "buy milk")
	if err := c.WriteSpoken(id, audio, "Journal", false); err != nil {
		t.Fatal(err)
	}
	if p, text := noteOf(t, c, id); p != "Audire/Groceries.md" || !strings.HasSuffix(text, "- [ ] Milk\n") {
		t.Fatalf("%s\n%s", p, text)
	}
}

// Speaking into a note on the atrium's reader: the words go to it and what it writes comes back, and neither copy of the
// note is touched, even one changed on both sides meanwhile. Refused or out of reach, the words come back as they were.
func TestTheAtriumWritesWhatIsSpokenIntoANote(t *testing.T) {
	url, asked := sayer(t, "- Milk\n- Eggs")
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) { d.Audire = boundFiller{atriumFiller{url}, v} }
	t.Cleanup(func() { atriumMore = nil })
	a, c, _ := pairedTablet(t, map[string]string{"List.md": "- Bread\n"})
	id := idOf(t, c, "List.md")
	audio := saidIn(t, c, id, "milk and eggs")
	_, ver, _ := c.v.ReadNote(id)
	if _, err := c.v.WriteNote(id, []byte("- Bread\n- Mine here\n"), ver); err != nil {
		t.Fatal(err)
	}
	_, ver, _ = a.v.ReadNote(id)
	if _, err := a.v.WriteNote(id, []byte("- Bread\n- Theirs there\n"), ver); err != nil {
		t.Fatal(err)
	}
	js, err := c.AddSpoken(id, `{"list":true}`, audio)
	var add speak.Addition
	if err != nil || json.Unmarshal([]byte(js), &add) != nil || strings.Join(add.Items, ",") != "Milk,Eggs" || add.Why != "" {
		t.Fatal(js, err)
	}
	theirs, _, _ := a.v.ReadNote(id)
	if _, mine := noteOf(t, c, id); mine != "- Bread\n- Mine here\n" || string(theirs) != "- Bread\n- Theirs there\n" {
		t.Fatalf("a note was changed:\n%s\n%s", mine, theirs)
	}

	n := *asked
	for _, words := range []string{"locked", strings.Repeat("word ", speak.MaxWords/4)} { // kept from the AI, and too long to write up
		js, err = c.AddSpoken(id, `{"list":true}`, saidIn(t, c, id, words))
		add = speak.Addition{}
		if err != nil || json.Unmarshal([]byte(js), &add) != nil || strings.TrimSpace(add.Text) != strings.TrimSpace(words) || (words == "locked") != strings.Contains(add.Why, "kept from the AI") || *asked != n {
			t.Fatalf("%.200s %v", js, err)
		}
	}
	a.stop()
	js, err = c.AddSpoken(id, `{"list":true}`, audio)
	if err != nil || !strings.Contains(js, `"text":"milk and eggs\n"`) || !strings.Contains(js, "couldn't be reached") {
		t.Fatal(js, err)
	}
}
