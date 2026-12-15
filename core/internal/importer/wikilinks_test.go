package importer

import "testing"

func TestRewriteWikilinks(t *testing.T) {
	resolve := func(target string) (string, bool) {
		switch target {
		case "Note":
			return "Note.md", true
		case "My Note":
			return "sub/My Note.md", true
		case "pic.png":
			return "att/pic.png", true
		}
		return "", false
	}

	cases := []struct {
		name string
		in   string
		want string
		left int
	}{
		{
			name: "plain note",
			in:   "[[Note]]",
			want: "[Note](Note.md)",
		},
		{
			name: "alias is the shown text",
			in:   "[[My Note|shown]]",
			want: "[shown](sub/My%20Note.md)",
		},
		{
			name: "heading becomes an anchor",
			in:   "[[My Note#Some Head]]",
			want: "[My Note#Some Head](sub/My%20Note.md#some-head)",
		},
		{
			name: "heading in this note is left alone",
			in:   "[[#Local head]]",
			want: "[[#Local head]]",
		},
		{
			name: "embedded image",
			in:   "![[pic.png]]",
			want: "![pic.png](att/pic.png)",
		},
		{
			name: "embedded image with a size",
			in:   "![[pic.png|300]]",
			want: "![pic.png](att/pic.png)",
		},
		{
			name: "embedded note becomes a link",
			in:   "![[Note]]",
			want: "[Note](Note.md)",
		},
		{
			name: "unknown target left as written",
			in:   "[[Missing]]",
			want: "[[Missing]]",
			left: 1,
		},
		{
			name: "unknown embedded file left as written",
			in:   "![[gone.png]]",
			want: "![[gone.png]]",
			left: 1,
		},
		{
			name: "brackets in the shown text are escaped",
			in:   "[[Note|a[b]]",
			want: "[a\\[b](Note.md)",
		},
		{
			name: "link among other text",
			in:   "see [[Note]] here",
			want: "see [Note](Note.md) here",
		},
		{
			name: "inline code is untouched",
			in:   "a `[[Note]]` b",
			want: "a `[[Note]]` b",
		},
		{
			name: "backtick fence is untouched",
			in:   "```\n[[Note]]\n```\n",
			want: "```\n[[Note]]\n```\n",
		},
		{
			name: "tilde fence is untouched",
			in:   "~~~\n[[Missing]]\n~~~\n",
			want: "~~~\n[[Missing]]\n~~~\n",
		},
		{
			name: "unclosed link is left alone",
			in:   "[[Note",
			want: "[[Note",
		},
		{
			name: "multi-line note with a fence",
			in:   "Intro [[Note]]\n\n```\n[[Note]]\n~~~\n[[My Note|shown]]\n```\n\n`[[Note]]` [[Missing]]\n",
			want: "Intro [Note](Note.md)\n\n```\n[[Note]]\n~~~\n[[My Note|shown]]\n```\n\n" +
				"`[[Note]]` [[Missing]]\n",
			left: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, left := RewriteWikilinks(tc.in, resolve)
			if got != tc.want {
				t.Errorf("text:\n got %q\nwant %q", got, tc.want)
			}
			if left != tc.left {
				t.Errorf("left as written: got %d, want %d", left, tc.left)
			}
		})
	}
}
