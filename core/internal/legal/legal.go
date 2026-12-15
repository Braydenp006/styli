// Package legal holds the texts every Styli app shows under Settings, About: the privacy policy, the accessibility
// statement and the open-source licences. They are built into the core, so the apps, the web UI and the desktop app show
// the same words and none of them loads anything from the internet. privacy.md is also the policy's public address (the
// repo's copy), for the app stores. licences.txt is made by tools/licenses/gen.sh.
package legal

import _ "embed"

//go:embed privacy.md
var privacy string

//go:embed accessibility.md
var accessibility string

//go:embed licences.txt
var licences string

// Text returns the document called name ("privacy", "accessibility" or "licences"), or "" for any other name.
func Text(name string) string {
	switch name {
	case "privacy":
		return privacy
	case "accessibility":
		return accessibility
	case "licences":
		return licences
	}
	return ""
}
