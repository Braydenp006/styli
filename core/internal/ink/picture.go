package ink

import "regexp"

var pictureName = regexp.MustCompile(`^pictures/[0-9a-f]{64}\.[a-z0-9]{1,5}$`)

// PictureName says whether a page's picture file name is one the apps make: "pictures/", the picture's SHA-256 in hex,
// a dot and a short extension. Any other name (one with "..", a slash too many) came from a damaged or hostile page:
// the picture is treated as missing, and the rest of the page is kept.
func PictureName(file string) bool { return pictureName.MatchString(file) }
