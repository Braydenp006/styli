package mobile

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"

	"styli/core/internal/aiqueue"
	"styli/core/internal/localai"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
)

// Reading handwriting on this device (Settings, On-device AI): the atrium's own AI queue, run here with only the
// on-device reader set (localai.Transport), so a notebook is read with the same prompts and written and merged with
// the person's edits the same way. It reads only what the person asks for: the idle wait is longer than anyone keeps a
// notebook open, and the filer, linker and topic names have no reader, so they do nothing. It is opened on the first
// Convert and runs until Close.

// manualIdle is "never by itself": a page is read only once Convert asks for it.
const manualIdle = 1 << 20 // minutes, about two years

// convertsHere is whether Convert reads notebooks on this device rather than on the atrium.
func (c *Core) convertsHere() bool {
	return localAIShown && c.localStore().Task(localai.TaskVision).Enabled
}

// ConvertsHere tells the app that Convert works with no atrium: notebooks are read on this device.
func (c *Core) ConvertsHere() bool { return c.convertsHere() }

// RelatedHere tells the app that Related is found on this device. It looks through every note here, so the app asks
// only when the person opens the related notes, never by itself.
func (c *Core) RelatedHere() bool {
	return localAIShown && c.localStore().Task(localai.TaskEmbedding).Enabled
}

// onDevice is the reader.Client that answers in this process, with the model chosen for each task.
func (c *Core) onDevice() reader.Client {
	return reader.Client{HTTP: &http.Client{Transport: localai.Transport{For: c.runnerFor}}}
}

func (c *Core) hereQueue() (*aiqueue.Queue, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hereQ != nil {
		return c.hereQ, nil
	}
	q, err := aiqueue.Open(filepath.Join(c.configDir, "ai-here"), c.v, c.set, nil, aiqueue.Options{
		Client: c.onDevice(),
		AI: func() settings.AI {
			hub := c.set.Hub().AI // the person's choices of how notebooks are read
			return settings.AI{Conversion: settings.Reader{Server: localai.Server, Model: localai.TaskVision}, IdleMinutes: manualIdle,
				DefaultProfile: hub.DefaultProfile, DefaultPDFProfile: hub.DefaultPDFProfile, PDFPresets: hub.PDFPresets, QuickNotesStay: true}
		},
		Wrote: func(string) { c.Rescan() }, // the new text syncs like any edit
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); q.Run(ctx) }()
	c.hereQ, c.hereStop, c.hereDone = q, cancel, done
	return q, nil
}

// stopHere stops the on-device queue, if it runs, and waits for it.
func (c *Core) stopHere() {
	c.mu.Lock()
	q, stop, done := c.hereQ, c.hereStop, c.hereDone
	c.hereQ, c.hereStop, c.hereDone = nil, nil, nil
	c.mu.Unlock()
	if q == nil {
		return
	}
	stop()
	<-done
	q.Close()
}

// lockedOnAtrium is whether the atrium says the AI is to keep out of the note. Offline or unpaired, nothing is known
// and the person's tap stands.
func (c *Core) lockedOnAtrium(id string) bool {
	s, err := c.AiFlags(id)
	if err != nil {
		return false
	}
	var f struct {
		Locked bool `json:"locked"`
	}
	return json.Unmarshal([]byte(s), &f) == nil && f.Locked
}

func convertHere(q *aiqueue.Queue, id string, do func() error) (string, error) {
	if do != nil {
		if err := do(); err != nil {
			return "", err
		}
	}
	p, err := q.NoteProgress(id)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	return string(b), err
}

func (c *Core) convertNowHere(id string) (string, error) {
	if c.lockedOnAtrium(id) {
		return "", aiqueue.ErrLockedNote
	}
	if err := c.settle(); err != nil { // the newest strokes are on disk before they are read
		return "", err
	}
	q, err := c.hereQueue()
	if err != nil {
		return "", err
	}
	return convertHere(q, id, func() error { _, err := q.ConvertNow(id); return err })
}

// relatedHere is Related answered on this device: {"related":[{"id","title","folder","reason","score"}],"waiting":0}.
func (c *Core) relatedHere(id string) (string, error) {
	s, err := c.LinkNoteHere(id)
	if err != nil {
		return "", err
	}
	var got struct {
		Hits []localai.RelatedHit `json:"hits"`
	}
	if err := json.Unmarshal([]byte(s), &got); err != nil {
		return "", err
	}
	type rel struct {
		ID     string  `json:"id"`
		Title  string  `json:"title"`
		Folder string  `json:"folder"`
		Reason string  `json:"reason"`
		Score  float64 `json:"score"`
	}
	out := []rel{}
	for _, h := range got.Hits {
		dir, base := filepath.Split(h.Path)
		out = append(out, rel{ID: h.ID, Title: trimExt(base), Folder: filepath.Clean("/" + dir)[1:], Score: h.Score})
	}
	b, err := json.Marshal(map[string]any{"related": out, "waiting": 0})
	return string(b), err
}

func trimExt(name string) string { return name[:len(name)-len(filepath.Ext(name))] }
