package audire

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Folders inside the Audire folder: the Audire screens keep recordings in them (Dec 13, "store these audio clips in
// folders in this view"). A folder is an ordinary folder of the notes folder; a recording moves into one with the
// vault's Move, which takes its audio and transcript along.

// ErrBadFolder: the folder name can't be used.
var ErrBadFolder = errors.New("audire: that folder name can't be used")

// ErrFolderExists: a folder with that name, in any case (most disks fold case), is already in Folder.
var ErrFolderExists = errors.New("audire: that folder already exists")

// FolderPath is the notes-folder path of a folder named name inside Folder ("" is Folder itself), after checking the
// name: one part, no slashes, colons, < > " | ? *, no dot or space at either end.
func FolderPath(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Folder, nil
	}
	if len(name) > 100 || strings.ContainsAny(name, `/\:<>"|?*`) || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") ||
		strings.EqualFold(path.Ext(name), ".ink") {
		return "", ErrBadFolder
	}
	for _, r := range name {
		if r < 0x20 {
			return "", ErrBadFolder
		}
	}
	return Folder + "/" + name, nil
}

// MakeFolder makes folder name inside Folder in the notes folder at root, and answers its path. ErrFolderExists if it
// is there already. It stays on this device until a recording is moved into it: empty folders don't sync.
func MakeFolder(root, name string) (string, error) {
	p, err := FolderPath(name)
	if err != nil {
		return "", err
	}
	if es, _ := os.ReadDir(filepath.Join(root, Folder)); es != nil {
		for _, e := range es {
			if strings.EqualFold(e.Name(), path.Base(p)) {
				return "", ErrFolderExists
			}
		}
	}
	return p, os.MkdirAll(filepath.Join(root, filepath.FromSlash(p)), 0o755)
}

// Folders lists the folders directly inside Folder in the notes folder at root ("Audire/Meetings"), by name. Hidden
// folders and handwritten notebooks (folders named *.ink) are left out.
func Folders(root string) []string {
	es, err := os.ReadDir(filepath.Join(root, Folder))
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, e := range es {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if strings.EqualFold(path.Ext(e.Name()), ".ink") {
			continue
		}
		out = append(out, path.Join(Folder, e.Name()))
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}
