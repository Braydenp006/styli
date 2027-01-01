package vault

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// ErrShortcut is a Windows shortcut file (see WindowsShortcut) that is not in the vault already. It is an ErrBadPath, so
// callers that handle that need no change.
var ErrShortcut = fmt.Errorf("%w: a Windows shortcut file", ErrBadPath)

// WindowsShortcut says whether name is a file that Windows acts on when its folder is only looked at: it follows what a
// shortcut or desktop.ini names, even to another computer, and signs in there as the person. Styli brings none in, by
// import or sync, on any system, since a vault moves between them. One a person put in the vault themselves stays where
// it is.
func WindowsShortcut(name string) bool {
	name = strings.ToLower(strings.TrimRight(path.Base(name), ". "))
	switch path.Ext(name) {
	case ".lnk", ".url", ".scf", ".library-ms", ".searchconnector-ms":
		return true
	}
	return name == "desktop.ini"
}

// checkShortcuts refuses a shortcut file in want that cur does not have, with the same content, already: a vault from
// before this rule may hold one.
func checkShortcuts(cur, want Group) error {
	had := map[string]bool{}
	for _, f := range slices.Concat(cur.Files, cur.Gone) {
		if WindowsShortcut(f.Path) {
			had[f.Version] = true
		}
	}
	for _, f := range slices.Concat(want.Files, want.Gone) {
		if WindowsShortcut(f.Path) && !had[f.Version] {
			return ErrShortcut
		}
	}
	return nil
}
