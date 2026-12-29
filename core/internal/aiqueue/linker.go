package aiqueue

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"styli/core/internal/reader"
	"styli/core/internal/settings"
	"styli/core/internal/vault"
)

// The AI linker (design: "notes that belong together are linked"). Once no page is waiting, the loop asks the linking
// reader for a vector for a few notes at a time, each one's text embedded once it has been left alone for the idle
// time, and keeps the vector in ai.db. Every pair of stored vectors alike enough (AI.Threshold) becomes a candidate,
// and a chat reader (checker: the filing reader, else the conversion one) is asked about the best of them: its
// answer, one line YES with a reason or NO, is kept in links. It
// runs only while AI.LinkerOn is set and a linking reader is; its errors are the queue's trouble, never its end.

// maxLinkAsk is how many notes the linker embeds per pass of the loop, so a vault of many notes does not hog the reader.
const maxLinkAsk = 3

// maxLinkConfirm is how many pairs the linker asks the reader about per pass, for the same reason.
const maxLinkConfirm = 5

const initLinking = `
CREATE TABLE IF NOT EXISTS vectors (
	note_id TEXT PRIMARY KEY,
	hash    TEXT NOT NULL DEFAULT '', -- sha256 of the text the vector was made from
	model   TEXT NOT NULL DEFAULT '', -- the model that made it: another model's vector is not one to compare with
	dim     INTEGER NOT NULL DEFAULT 0,
	vec     BLOB NOT NULL DEFAULT '', -- L2-normalised, little-endian float32
	seen_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS link_candidates (
	a      TEXT NOT NULL, -- the two notes, a < b, so a pair is kept once
	b      TEXT NOT NULL,
	score  REAL NOT NULL DEFAULT 0, -- how alike: the dot of their vectors
	hash_a TEXT NOT NULL DEFAULT '', -- the text each was when the score was made
	hash_b TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (a, b));
CREATE TABLE IF NOT EXISTS links (
	a      TEXT NOT NULL,
	b      TEXT NOT NULL,
	state  TEXT NOT NULL, -- confirmed, rejected or dismissed
	reason TEXT NOT NULL DEFAULT '', -- why the reader linked them (confirmed only)
	score  REAL NOT NULL DEFAULT 0,
	hash_a TEXT NOT NULL DEFAULT '',
	hash_b TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (a, b));
CREATE INDEX IF NOT EXISTS link_candidates_b ON link_candidates (b);
CREATE INDEX IF NOT EXISTS links_b ON links (b);
CREATE TABLE IF NOT EXISTS topic_names (
	key  TEXT PRIMARY KEY, -- topicKey of the topic's notes
	name TEXT NOT NULL DEFAULT '',
	icon TEXT); -- the reader's icon name (topicicons.go); NULL for a topic named before icons, '' for none
CREATE TABLE IF NOT EXISTS nexus_layout (
	id TEXT PRIMARY KEY, -- a note's id
	x  REAL NOT NULL, -- where the Nexus map last settled it
	y  REAL NOT NULL,
	tone REAL NOT NULL DEFAULT -1)` // where along the palette its topic's colour sat, 0..1; -1 for none

// link is one pass of the linker. It does nothing, and is never an error, while the linker is off or no linking
// reader is set.
// checker is the reader that answers whether a pair belongs together: a chat question, which an embedding model
// cannot answer. The filing reader (text) if set, else the conversion reader; empty when neither is.
func checker(ai settings.AI) settings.Reader {
	if ai.Filing.Server != "" {
		return ai.Filing
	}
	return ai.Conversion
}

// errNoChecker is why pairs wait when no reader is set to check them.
var errNoChecker = errors.New("no reader to check the pairs: set the filing or conversion reader in Settings, AI")

// link is one pass of the linker. Its outcome is kept for Settings: the error, or nothing once a pass goes through.
func (q *Queue) link(ctx context.Context) error {
	err := q.linkPass(ctx)
	if ctx.Err() == nil {
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		q.linkTrouble.Store(msg)
	}
	return err
}

func (q *Queue) linkPass(ctx context.Context) error {
	force := q.Forced()
	ai := q.ai()
	if !ai.LinkerOn || ctx.Err() != nil {
		return nil
	}
	cfg := ai.Linking
	if cfg.Server == "" {
		return nil
	}
	groups, err := q.v.List()
	if err != nil {
		return err
	}
	if err := q.dropVectors(groups); err != nil {
		return err
	}
	if len(q.hashes) > 2*len(groups)+64 { // notes gone from the vault
		q.hashes = nil
	}
	now, idle := q.now().Unix(), int64(ai.Idle()/time.Second)
	threshold := ai.Threshold()
	// What is stored is read once for the pass, not once a note: the locks and the vectors' states, and the vectors
	// themselves when the first note is embedded.
	locks, err := q.lockedNotes()
	if err != nil {
		return err
	}
	stored, err := q.vectorStates()
	if err != nil {
		return err
	}
	var others map[string]otherVec
	var linked int
	for _, g := range groups {
		if linked == maxLinkAsk && !force { // "find related notes now" has no cap
			break
		}
		if locks[g.ID] {
			continue
		}
		title, hash, ok := q.textHash(g)
		if !ok {
			continue
		}
		due, err := q.linkDue(g.ID, hash, cfg.Model, stored, now, idle, force)
		if err != nil {
			return err
		}
		if stored[g.ID].hash != hash {
			delete(others, g.ID) // linkDue let go of the vector: it was of the old text
		}
		if !due {
			continue
		}
		if locked, err := q.Locked(g.ID); err != nil { // locked since the pass began: it can take hours
			return err
		} else if locked {
			continue
		}
		title, text, ok := q.noteText(g)
		if !ok {
			continue
		}
		if sum := sha256.Sum256([]byte(text)); hex.EncodeToString(sum[:]) != hash {
			continue // changed since it was listed: the next pass sees it
		}
		vec, err := q.client.Embed(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, title+"\n\n"+clip(text, 1500))
		if err != nil {
			return fmt.Errorf("embedding with %s: %w", cfg.Model, err)
		}
		if err := q.keepVector(g.ID, hash, cfg.Model, vec); err != nil {
			return err
		}
		if others == nil {
			if others, err = q.vectors(cfg.Model); err != nil {
				return err
			}
		}
		others[g.ID] = otherVec{hash, unit(vec)}
		if err := q.findCandidates(g.ID, others, threshold); err != nil {
			return err
		}
		linked++
	}
	check := checker(ai)
	if check.Server == "" {
		if q.LinkWaiting() > 0 {
			return errNoChecker
		}
	} else if err := q.confirmLinks(ctx, check, force); err != nil {
		return fmt.Errorf("checking related notes with %s: %w", check.Model, err)
	}
	if force {
		return q.settleForce()
	}
	return nil
}

// textHash is a note's title and the hash of its text, as noteText would give them. Each pass of the linker looks at
// every note, so the hash is kept for the note's revision: a note is read again only once it has changed.
func (q *Queue) textHash(g vault.Group) (title, hash string, ok bool) {
	if h, kept := q.hashes[g.ID]; kept && g.Rev != 0 && h.rev == g.Rev {
		return h.title, h.hash, h.ok
	}
	title, text, ok := q.noteText(g)
	sum := sha256.Sum256([]byte(text))
	hash = hex.EncodeToString(sum[:])
	if q.hashes == nil {
		q.hashes = map[string]textHash{}
	}
	q.hashes[g.ID] = textHash{g.Rev, title, hash, ok}
	return title, hash, ok
}

type textHash struct {
	rev         uint64
	title, hash string
	ok          bool
}

// forceUntil is when "find related notes now" stops being asked for, in unix seconds; 0 for not asked. (shortcut: in memory,
// so a restart forgets it; the person asks again.)

// LinkNow asks for every note to be embedded and every pair above the threshold to be looked at now: no idle wait, no
// cap per pass. It waits for the notebooks still being read, whose Markdown is what is embedded, and ends by itself
// once nothing is waiting (or after two hours). It is an error while the linker is off.
func (q *Queue) LinkNow() error {
	ai := q.ai()
	if !ai.LinkerOn || ai.Linking.Server == "" {
		return errors.New("finding related notes is off: turn it on in Settings, AI, and set the linking reader")
	}
	q.forceUntil.Store(q.now().Add(2 * time.Hour).Unix())
	q.poke()
	return nil
}

// Forced is whether "find related notes now" is on.
func (q *Queue) Forced() bool { return q.forceUntil.Load() > q.now().Unix() }

// nightly starts "find related notes now" once a day, at the hour the settings name. The day it last ran is kept in
// memory, so a restart within that hour may start it again, which only repeats the work.
func (q *Queue) nightly() {
	ai := q.ai()
	if !ai.LinkNightly || !ai.LinkerOn || ai.Linking.Server == "" {
		return
	}
	now := q.now()
	if now.Hour() != ai.LinkHour {
		return
	}
	day := now.Format("2006-01-02")
	if day == q.nightlyDay {
		return
	}
	q.nightlyDay = day
	if err := q.LinkNow(); err != nil {
		q.trouble(err)
	}
}

// settleForce ends a forced pass when no page is waiting or being read, no note is waiting to be written, and nothing is
// left to ask about; otherwise it stays on for the next pass.
func (q *Queue) settleForce() error {
	var busy int
	if err := q.db.QueryRow(`SELECT (SELECT count(*) FROM pages WHERE live=1 AND state IN ('pending','running'))
		+ (SELECT count(*) FROM notes WHERE dirty=1 AND locked=0)
		+ (SELECT count(*) FROM link_candidates)`).Scan(&busy); err != nil {
		return err
	}
	if busy == 0 {
		q.forceUntil.Store(0)
	}
	return nil
}

// LinkTrouble is why the last linking pass failed, or "" when it went through.
func (q *Queue) LinkTrouble() string {
	s, _ := q.linkTrouble.Load().(string)
	return s
}

// LinkWaiting is how many pairs wait to be looked at.
func (q *Queue) LinkWaiting() int {
	var n int
	q.db.QueryRow(`SELECT count(*) FROM link_candidates`).Scan(&n)
	return n
}

// vectorState is what linkDue goes by: what a note's stored vector was made from.
type vectorState struct {
	seen        int64
	hash, model string
}

func (q *Queue) vectorStates() (map[string]vectorState, error) {
	rows, err := q.db.Query(`SELECT note_id, seen_at, hash, model FROM vectors`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]vectorState{}
	for rows.Next() {
		var id string
		var s vectorState
		if err := rows.Scan(&id, &s.seen, &s.hash, &s.model); err != nil {
			return nil, err
		}
		out[id] = s
	}
	return out, rows.Err()
}

// otherVec is a note's vector and the hash of the text it was made from.
type otherVec struct {
	hash string
	vec  []float32
}

// vectors is every stored vector the model made, by note.
func (q *Queue) vectors(model string) (map[string]otherVec, error) {
	rows, err := q.db.Query(`SELECT note_id, hash, vec FROM vectors WHERE model=?`, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]otherVec{}
	for rows.Next() {
		var id string
		var o otherVec
		var b sql.RawBytes
		if err := rows.Scan(&id, &o.hash, &b); err != nil {
			return nil, err
		}
		o.vec = decodeVec(b)
		out[id] = o
	}
	return out, rows.Err()
}

// linkDue is whether the note is to be embedded now: its text unchanged for the idle time, and not already embedded as
// it stands by this model (stored says). The first look starts the clock.
func (q *Queue) linkDue(id, hash, model string, stored map[string]vectorState, now, idle int64, force bool) (bool, error) {
	have, ok := stored[id]
	if !ok {
		_, err := q.db.Exec(`INSERT INTO vectors (note_id, seen_at, hash) VALUES (?,?,?)`, id, now, hash)
		return force && err == nil, err
	}
	if have.hash != hash { // written on since: the clock starts again, and the stored vector is of the old text
		_, err := q.db.Exec(`INSERT INTO vectors (note_id, seen_at, hash) VALUES (?,?,?) ON CONFLICT (note_id) DO UPDATE SET seen_at=excluded.seen_at, hash=excluded.hash, model='', vec=''`, id, now, hash)
		return force && err == nil, err
	}
	return have.model != model && (force || have.seen+idle <= now), nil
}

// findCandidates comes after a note is embedded: its old candidates go, so do the links of its last text (a pair whose
// note changed is asked about again; a dismissed one never is, whatever the hashes), and every other vector of
// the same model (others, the note's own among them) that is alike enough becomes a candidate. There is no cut-off:
// every pair over the threshold waits. A pair that was linked, or rejected, as both notes stand is not asked about again.
func (q *Queue) findCandidates(id string, others map[string]otherVec, threshold float64) error {
	hash, vec := others[id].hash, others[id].vec
	if _, err := q.db.Exec(`DELETE FROM link_candidates WHERE a=? OR b=?`, id, id); err != nil {
		return err
	}
	if _, err := q.db.Exec(`DELETE FROM links WHERE ((a=? AND hash_a<>?) OR (b=? AND hash_b<>?)) AND state<>'dismissed'`, id, hash, id, hash); err != nil {
		return err
	}
	for other, o := range others {
		if other == id {
			continue
		}
		score := dot(vec, o.vec)
		if float64(score) < threshold {
			continue
		}
		a, b, hA, hB := id, other, hash, o.hash
		if a > b {
			a, b, hA, hB = b, a, hB, hA
		}
		err := q.db.QueryRow(`SELECT 1 FROM links WHERE a=? AND b=? AND (state='dismissed' OR (hash_a=? AND hash_b=?))`, a, b, hA, hB).Scan(new(int))
		if err == nil {
			continue // linked, rejected or dismissed as the notes stand: not asked about again
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := q.db.Exec(`INSERT INTO link_candidates (a, b, score, hash_a, hash_b) VALUES (?,?,?,?,?)
			ON CONFLICT (a, b) DO UPDATE SET score=excluded.score, hash_a=excluded.hash_a, hash_b=excluded.hash_b`,
			a, b, score, hA, hB); err != nil {
			return err
		}
	}
	return nil
}

// cand is one pair waiting to be asked about.
type cand struct {
	a, b         string
	hashA, hashB string
	score        float32
}

// confirmLinks asks the linking reader about the best candidates, at most maxLinkConfirm a pass, and keeps the answer
// in links: YES with a reason is confirmed, anything else is rejected. A reader error is returned, as the filer's is,
// leaving the candidate for the next pass.
func (q *Queue) confirmLinks(ctx context.Context, cfg settings.Reader, force bool) error {
	limit := maxLinkConfirm
	if force {
		limit = -1 // no cap: SQLite reads a negative LIMIT as none
	}
	rows, err := q.db.Query(`SELECT a, b, score, hash_a, hash_b FROM link_candidates ORDER BY score DESC, a, b LIMIT ?`, limit)
	if err != nil {
		return err
	}
	var cs []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.a, &c.b, &c.score, &c.hashA, &c.hashB); err != nil {
			rows.Close()
			return err
		}
		cs = append(cs, c)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for i, c := range cs {
		if force && i >= maxLinkConfirm && !q.Forced() {
			return nil // the time asked for is up: the rest waits for the next passes
		}
		text, ok, err := q.linkText(c.a, c.b)
		if err != nil {
			return err
		}
		if !ok { // a note gone, or holding no text any more: the pair is dropped, not asked about
			if _, err := q.db.Exec(`DELETE FROM link_candidates WHERE a=? AND b=?`, c.a, c.b); err != nil {
				return err
			}
			continue
		}
		answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, promptFor("link"), text)
		if err != nil {
			return err
		}
		state, reason := "rejected", ""
		if yes, why := linkAnswer(answer); yes {
			state, reason = "confirmed", why
		}
		if _, err := q.db.Exec(`INSERT INTO links (a, b, state, reason, score, hash_a, hash_b) VALUES (?,?,?,?,?,?,?)
			ON CONFLICT (a, b) DO UPDATE SET state=excluded.state, reason=excluded.reason, score=excluded.score, hash_a=excluded.hash_a, hash_b=excluded.hash_b`,
			c.a, c.b, state, reason, c.score, c.hashA, c.hashB); err != nil {
			return err
		}
		if _, err := q.db.Exec(`DELETE FROM link_candidates WHERE a=? AND b=?`, c.a, c.b); err != nil {
			return err
		}
	}
	return nil
}

// linkText is the two notes as the linking reader sees them: titles and the first 600 bytes of each. ok false when
// either is gone from the vault or holds no text, so the pair is dropped rather than asked about.
func (q *Queue) linkText(a, b string) (string, bool, error) {
	var parts [2]string
	for i, id := range [2]string{a, b} {
		g, err := q.v.Get(id)
		if err != nil {
			return "", false, nil
		}
		title, text, ok := q.noteText(g)
		if !ok {
			return "", false, nil
		}
		parts[i] = title + "\n\n" + clip(text, 600)
	}
	return "Note 1: " + parts[0] + "\n\nNote 2: " + parts[1], true, nil
}

// linkAnswer is the reader's answer to a link question: yes and why, or no. Anything else — a second line, a YES
// without a reason — counts as no. The reason is cut to 120 bytes on a rune boundary.
func linkAnswer(answer string) (bool, string) {
	line := strings.TrimSpace(answer)
	if strings.ContainsAny(line, "\r\n") {
		return false, ""
	}
	reason, ok := strings.CutPrefix(line, "YES: ")
	if !ok {
		return false, ""
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return false, ""
	}
	return true, clip(reason, 120)
}

// keepVector stores a note's vector, L2-normalised, so how alike two notes are is one dot product.
func (q *Queue) keepVector(id, hash, model string, vec []float32) error {
	_, err := q.db.Exec(`INSERT INTO vectors (note_id, hash, model, dim, vec) VALUES (?,?,?,?,?)
		ON CONFLICT (note_id) DO UPDATE SET hash=excluded.hash, model=excluded.model, dim=excluded.dim, vec=excluded.vec`,
		id, hash, model, len(vec), encodeVec(unit(vec)))
	return err
}

// dropVectors deletes the vectors of notes that are gone from the vault, and of locked ones, with their candidates and
// links: neither is linked, and a locked note is none of the linker's business.
func (q *Queue) dropVectors(groups []vault.Group) error {
	here := map[string]bool{}
	for _, g := range groups {
		here[g.ID] = true
	}
	locked, err := q.lockedNotes()
	if err != nil {
		return err
	}
	ids, err := q.ids(`SELECT note_id FROM vectors`)
	if err != nil {
		return err
	}
	for id := range ids {
		if here[id] && !locked[id] {
			continue
		}
		if _, err := q.db.Exec(`DELETE FROM vectors WHERE note_id=?`, id); err != nil {
			return err
		}
		for _, s := range []string{
			`DELETE FROM link_candidates WHERE a=? OR b=?`,
			`DELETE FROM links WHERE a=? OR b=?`,
		} {
			if _, err := q.db.Exec(s, id, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Related is one note linked to another, for the API.
type Related struct {
	ID     string  `json:"id"`
	Reason string  `json:"reason"`
	Score  float32 `json:"score"`
}

// Related is the note's confirmed links, best first: only those whose other note is still in the vault and not locked,
// so nothing the person took charge of shows.
func (q *Queue) Related(noteID string) ([]Related, error) {
	rows, err := q.db.Query(`SELECT a, b, reason, score FROM links WHERE (a=? OR b=?) AND state='confirmed' ORDER BY score DESC, a, b`, noteID, noteID)
	if err != nil {
		return nil, err
	}
	type link struct {
		other, reason string
		score         float32
	}
	var ls []link
	for rows.Next() {
		var a, b, reason string
		var score float32
		if err := rows.Scan(&a, &b, &reason, &score); err != nil {
			rows.Close()
			return nil, err
		}
		other := a
		if other == noteID {
			other = b
		}
		ls = append(ls, link{other, reason, score})
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	groups, err := q.v.List()
	if err != nil {
		return nil, err
	}
	here := map[string]bool{}
	for _, g := range groups {
		here[g.ID] = true
	}
	var out []Related
	for _, l := range ls {
		if !here[l.other] {
			continue
		}
		locked, err := q.Locked(l.other)
		if err != nil {
			return nil, err
		}
		if locked {
			continue
		}
		out = append(out, Related{ID: l.other, Reason: l.reason, Score: l.score})
	}
	return out, nil
}

// Dismiss puts a pair of notes out of the linker's mind for good, even before it was ever asked about: it is never
// linked, and never asked about, whatever happens to the notes.
func (q *Queue) Dismiss(a, b string) error {
	if a > b {
		a, b = b, a
	}
	if _, err := q.db.Exec(`DELETE FROM link_candidates WHERE a=? AND b=?`, a, b); err != nil {
		return err
	}
	_, err := q.db.Exec(`INSERT INTO links (a, b, state) VALUES (?,?,'dismissed') ON CONFLICT (a, b) DO UPDATE SET state='dismissed', reason=''`, a, b)
	return err
}

// LinkProgress is how many pairs are waiting to be asked about, for the API.
func (q *Queue) LinkProgress() (waiting int, err error) {
	err = q.db.QueryRow(`SELECT count(*) FROM link_candidates`).Scan(&waiting)
	return
}

// dot is how alike two unit vectors are: their dot product, 1 for the same direction.
func dot(a, b []float32) float32 {
	var s float32
	for i := 0; i < len(a) && i < len(b); i++ {
		s += a[i] * b[i]
	}
	return s
}

// unit is v scaled to length 1; one of no length is left alone.
func unit(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return v
	}
	n := float32(math.Sqrt(sum))
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = x / n
	}
	return out
}

// encodeVec is a vector as little-endian float32, and decodeVec is it back.
func encodeVec(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

func decodeVec(b []byte) []float32 {
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}

// Edge is one confirmed link between two notes, for the Nexus.
type Edge struct {
	A      string  `json:"a"`
	B      string  `json:"b"`
	Reason string  `json:"reason"`
	Score  float32 `json:"score"`
}

// Edges is every confirmed link whose two notes are in the vault and not locked.
func (q *Queue) Edges() ([]Edge, error) {
	rows, err := q.db.Query(`SELECT a, b, reason, score FROM links WHERE state='confirmed' ORDER BY score DESC, a, b`)
	if err != nil {
		return nil, err
	}
	var all []Edge
	for rows.Next() {
		var e Edge
		if err := rows.Scan(&e.A, &e.B, &e.Reason, &e.Score); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, e)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	groups, err := q.v.List()
	if err != nil {
		return nil, err
	}
	here := map[string]bool{}
	for _, g := range groups {
		here[g.ID] = true
	}
	locked := map[string]bool{}
	var out []Edge
	for _, e := range all {
		if !here[e.A] || !here[e.B] {
			continue
		}
		for _, id := range []string{e.A, e.B} {
			if _, ok := locked[id]; !ok {
				l, err := q.Locked(id)
				if err != nil {
					return nil, err
				}
				locked[id] = l
			}
		}
		if !locked[e.A] && !locked[e.B] {
			out = append(out, e)
		}
	}
	return out, nil
}
