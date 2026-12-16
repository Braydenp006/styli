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

// MakeFolder makes folder name inside parent (Folder, or one of its folders such as "Audire/Work"; "" is Folder) in the
// notes folder at root, and answers its path. ErrFolderExists if it is there already. It stays on this device until a
// recording is moved into it: empty folders don't sync.
func MakeFolder(root, parent, name string) (string, error) {
	p, err := FolderPath(name)
	if err != nil {
		return "", err
	}
	if parent = strings.Trim(path.Clean("/"+parent), "/"); parent == "" || parent == "." {
		parent = Folder
	}
	if parent != Folder && !strings.HasPrefix(parent, Folder+"/") {
		return "", ErrBadFolder
	}
	for _, part := range strings.Split(parent, "/")[1:] { // each part of a folder inside Audire is a name like any other
		if _, err := FolderPath(part); err != nil {
			return "", err
		}
	}
	p = parent + "/" + path.Base(p)
	if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(parent))); parent != Folder && (err != nil || !st.IsDir()) {
		return "", ErrBadFolder
	}
	if es, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(parent))); es != nil {
		for _, e := range es {
			if strings.EqualFold(e.Name(), path.Base(p)) {
				return "", ErrFolderExists
			}
		}
	}
	return p, os.MkdirAll(filepath.Join(root, filepath.FromSlash(p)), 0o755)
}

// Folders lists the folders inside Folder in the notes folder at root, at every depth ("Audire/Meetings",
// "Audire/Meetings/Team"), each after its parent, by name. Hidden folders and handwritten notebooks (folders named
// *.ink) are left out, with what is inside them.
func Folders(root string) []string {
	out := []string{}
	var walk func(rel string)
	walk = func(rel string) {
		es, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return
		}
		sort.Slice(es, func(i, j int) bool { return strings.ToLower(es[i].Name()) < strings.ToLower(es[j].Name()) })
		for _, e := range es {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.EqualFold(path.Ext(e.Name()), ".ink") {
				continue
			}
			p := path.Join(rel, e.Name())
			out = append(out, p)
			if strings.Count(p, "/") < 8 { // deep enough for anyone; stops a link loop
				walk(p)
			}
		}
	}
	walk(Folder)
	return out
}
