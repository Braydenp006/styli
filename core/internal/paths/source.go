package paths

import (
	"crypto/sha256"
	"encoding/hex"

	"styli/core/internal/vault"
)

// What an overview is made from.

// NoteText is the Markdown of a note: a typed note's own text, or what the
// reader made of a handwritten one (empty until it has read it).
func NoteText(v *vault.Vault, id string) ([]byte, error) {
	g, err := v.Get(id)
	if err != nil {
		return nil, err
	}
	if g.Dir != "" {
		b, _, err := v.NotebookNote(id)
		return b, err
	}
	b, _, err := v.ReadNote(id)
	return b, err
}

// SourceTag names the text of the notes ids, in order, as an overview was
// written from it: when any of them changes, so does the tag. ok is false
// when a note cannot be read here (not on this device, or gone).
func SourceTag(v *vault.Vault, ids []string) (string, bool) {
	h := sha256.New()
	for _, id := range ids {
		b, err := NoteText(v, id)
		if err != nil {
			return "", false
		}
		h.Write([]byte(id))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16], true
}
