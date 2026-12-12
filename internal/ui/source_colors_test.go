package ui

import (
	"reflect"
	"strings"
	"testing"

	"pairti-lense/internal/doc"
)

func TestLargeMarkdownSourceColors(t *testing.T) {
	prose := strings.Repeat("The reading was 14.5, within range. ", 2000)
	for _, tail := range []string{"", "\n", "\n## Last heading", "\n>\nThe quoted reading was recorded.\n", "\n ~~one\nThe reading was recorded.\nend~~.", "\n# H\n\nText\n", "\nA **bold** word", "\n```go\nvar x int\n```", "\nÉté", "\n<!-- hidden\ncomment -->"} {
		text := "## Results\n\n" + prose + tail
		if !reflect.DeepEqual(mergePlain(markdownSourceColors(text)), mergePlain(doc.MarkdownLines(text))) {
			t.Fatalf("highlighting changed with suffix %q", tail)
		}
	}
}

// Chroma splits even identical text styles at its 8192-byte token limit.
func mergePlain(rows [][]doc.Span) [][]doc.Span {
	for i, row := range rows {
		var joined []doc.Span
		for _, sp := range row {
			style := sp
			style.Text = ""
			if len(joined) > 0 && style == (doc.Span{}) {
				prev := joined[len(joined)-1]
				prev.Text = ""
				if prev == style {
					joined[len(joined)-1].Text += sp.Text
					continue
				}
			}
			joined = append(joined, sp)
		}
		rows[i] = joined
	}
	return rows
}
