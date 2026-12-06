package edit

// ReplaceSpan replaces a rune range. Passing the revision returned by the
// preceding edit coalesces a single cell session without grouping other editors.
func (b *Buffer) ReplaceSpan(start, end int, text string, previous uint64) uint64 {
	start, end = order(start, end, len(b.r))
	if previous == 0 || previous != b.revision {
		b.EndGroup()
		b.snapshot()
	} else {
		b.revision++
		b.textValid = false
		b.lineText = nil
	}
	replacement := []rune(text)
	result := make([]rune, 0, len(b.r)-(end-start)+len(replacement))
	result = append(result, b.r[:start]...)
	result = append(result, replacement...)
	result = append(result, b.r[end:]...)
	b.r = result
	b.pos = start
	b.col = b.column()
	b.mark = -1
	return b.revision
}

// Revision changes whenever the text changes, including Undo and Redo.
func (b *Buffer) Revision() uint64 { return b.revision }
