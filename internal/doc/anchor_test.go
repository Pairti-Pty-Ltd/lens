package doc

import "testing"

func TestGitHubAnchorKeepsTheNumberAndDropsTheDot(t *testing.T) {
	if got := GitHubAnchor("3. Allow one-click undo of the latest change"); got != "3-allow-one-click-undo-of-the-latest-change" {
		t.Fatalf("decision 3: %q", got)
	}
	if got := GitHubAnchor("8.5 Manage shared campaigns"); got != "85-manage-shared-campaigns" {
		t.Fatalf("section: %q", got)
	}
	if got := GitHubAnchor("  What's new? "); got != "whats-new" {
		t.Fatalf("punct: %q", got)
	}
}

func TestHeadingIDsSuffixRepeats(t *testing.T) {
	blocks := Blocks([]byte("# Notes\n\n# Notes\n\n## 8.5 Manage shared campaigns\n"))
	ids := HeadingIDs(blocks)
	got := map[string]bool{}
	for _, id := range ids {
		got[id] = true
	}
	for _, want := range []string{"notes", "notes-1", "85-manage-shared-campaigns"} {
		if !got[want] {
			t.Fatalf("ids %v missing %s", ids, want)
		}
	}
}
