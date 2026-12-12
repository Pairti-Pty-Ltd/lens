package doc

import (
	"github.com/yuin/goldmark/text"
	"reflect"
	"strings"
	"testing"
)

func TestIndexedBlockSourcePositions(t *testing.T) {
	const tail = "# Résultats\r\n\r\n> sample[^a]\r\n\r\n| A | B |\r\n|---|---|\r\n| α | β |\r\n\r\n[^a]: détail\r\n\r\n```go\r\nvar x int\r\n```"
	src := []byte(strings.Repeat("\r\n", 18000) + tail)
	// Render the same AST without the index to exercise the prefix-count path.
	root := markdown.Parser().Parse(text.NewReader(src))
	want := renderChildren(root, src, 0)
	got := Blocks(src)
	if !reflect.DeepEqual(want, got) {
		t.Fatal("indexed positions changed rendered blocks")
	}
}
