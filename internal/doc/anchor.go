package doc

import (
	"strconv"
	"strings"
	"unicode"
)

// GitHubAnchor is the fragment GitHub uses for a heading.
// Punctuation in the GitHub slug set is dropped, so "8.5" becomes "85",
// and a hyphen already in the words stays. Spaces become hyphens.
func GitHubAnchor(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r == '-' || r == '_':
			b.WriteRune(r)
		case githubPunct(r) || unicode.IsSpace(r):
			if unicode.IsSpace(r) {
				b.WriteByte('-')
			}
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// githubPunct is the punctuation GitHub's slugger removes, including the
// General Punctuation and Supplemental Punctuation blocks.
func githubPunct(r rune) bool {
	if r >= 0x2000 && r <= 0x206F || r >= 0x2E00 && r <= 0x2E7F {
		return true
	}
	switch r {
	case '\\', '\'', '!', '"', '#', '$', '%', '&', '(', ')', '*', '+', ',', '.', '/', ':', ';', '<', '=', '>', '?', '@', '[', ']', '^', '`', '{', '|', '}', '~':
		return true
	default:
		return false
	}
}

// HeadingIDs are the GitHub anchors for heading blocks, keyed by index in
// blocks. The first heading keeps the plain anchor. A later heading with the
// same anchor gets -1, -2, and so on. A heading with no anchor is absent.
func HeadingIDs(blocks []Block) map[int]string {
	used := map[string]struct{}{}
	out := map[int]string{}
	for i, bl := range blocks {
		if !IsHeading(bl.Kind) {
			continue
		}
		base := GitHubAnchor(bl.Text)
		if base == "" {
			continue
		}
		id := base
		if _, taken := used[id]; taken {
			for n := 1; ; n++ {
				candidate := base + "-" + strconv.Itoa(n)
				if _, taken := used[candidate]; !taken {
					id = candidate
					break
				}
			}
		}
		used[id] = struct{}{}
		out[i] = id
	}
	return out
}
