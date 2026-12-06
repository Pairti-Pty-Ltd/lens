package doc

import (
	"bytes"
	"sort"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// WikiMention identifies a referring source line, including its original text.
type WikiMention struct {
	Target, Context string
	Line            int
}

// WikiMentions extracts wiki links only from Markdown text that can carry links.
func WikiMentions(src []byte) []WikiMention {
	if !bytes.Contains(src, []byte("[[")) {
		return nil
	}
	starts := []int{0}
	for i, b := range src {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	_, front, _ := frontMatter(src)
	var mentions []WikiMention
	var cachedLine int
	var cachedText string
	lineText := func(line int) string {
		if cachedLine != line {
			stop := len(src)
			if line < len(starts) {
				stop = starts[line]
			}
			cachedText = strings.TrimSpace(string(src[starts[line-1]:stop]))
			cachedLine = line
		}
		return cachedText
	}
	root := markdown.Parser().Parse(text.NewReader(src))
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.CodeSpan, *ast.Image, *ast.Link:
			return ast.WalkSkipChildren, nil
		case *gridCell:
			for _, row := range n.rows {
				for _, cell := range row.cells {
					for _, ref := range WikiMentions([]byte(cell.String())) {
						ref.Line += row.first - 1
						ref.Context = lineText(ref.Line)
						mentions = append(mentions, ref)
					}
				}
			}
		case *ast.Text:
			start, end := n.Segment.Start, n.Segment.Stop
			if prev, ok := n.PreviousSibling().(*ast.Text); ok && prev.Segment.Stop == start {
				return ast.WalkContinue, nil
			}
			for next := n.NextSibling(); next != nil; next = next.NextSibling() {
				t, ok := next.(*ast.Text)
				if !ok || t.Segment.Start != end {
					break
				}
				end = t.Segment.Stop
			}
			line := sort.SearchInts(starts, start+1)
			for _, fragment := range bytes.Split(src[start:end], []byte{'\n'}) {
				if line > front && bytes.Contains(fragment, []byte("[[")) {
					for _, sp := range splitWiki(string(fragment)) {
						if target, ok := strings.CutPrefix(sp.Link, "wiki:"); ok {
							target, _, _ = strings.Cut(target, "#")
							mentions = append(mentions, WikiMention{target, lineText(line), line})
						}
					}
				}
				line++
			}
		}
		return ast.WalkContinue, nil
	})
	return mentions
}
