package edit

import "strings"

// Splice replaces the runes [From, To) of a buffer with Text.
type Splice struct {
	From, To int
	Text     string
}

// Touch is a run of lines an outside change produced, in the buffer after
// the change (0-based). Count 0 marks the point where lines were deleted.
type Touch struct{ Line, Count int }

// lineMove records that Old lines starting at Start (0-based, before the
// change) became New lines.
type lineMove struct{ Start, Old, New int }

// External is an outside change applied to a buffer.
type External struct {
	Touches []Touch
	moves   []lineMove
}

// Lines is how many lines the change touched, counting deletions once.
func (x External) Lines() int {
	n := 0
	for _, t := range x.Touches {
		n += max(1, t.Count)
	}
	return n
}

// MapLine moves a 0-based line from before the change to after it. A line
// inside replaced text keeps its offset into the replacement, clamped.
func (x External) MapLine(line int) int {
	shift := 0
	for _, m := range x.moves {
		switch {
		case line >= m.Start+m.Old:
			shift += m.New - m.Old
		case line >= m.Start:
			return m.Start + shift + min(line-m.Start, max(0, m.New-1))
		}
	}
	return line + shift
}

// termLines splits s into lines that keep their newline.
func termLines(s string) []string {
	if s == "" {
		return nil
	}
	out := strings.SplitAfter(s, "\n")
	if out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

type hunk struct {
	b0, b1 int
	lines  []string
}

func hunks(base, other []string) []hunk {
	var out []hunk
	for _, s := range tiles(base, other) {
		if s.changed {
			out = append(out, hunk{s.b0, s.b1, s.lines})
		}
	}
	return out
}

func overlaps(t, o hunk) bool {
	tIns, oIns := t.b0 == t.b1, o.b0 == o.b1
	switch {
	case tIns && oIns:
		return t.b0 == o.b0
	case tIns:
		return o.b0 < t.b0 && t.b0 < o.b1
	case oIns:
		return t.b0 < o.b0 && o.b0 < t.b1
	}
	return t.b0 < o.b1 && o.b0 < t.b1
}

// LiveMerge finds the splices that carry the change from base to theirs
// into ours, the writer's draft. ok is false when the change overlaps lines
// the writer changed, or the texts are too large to compare; the draft is
// then left for the writer to reconcile.
func LiveMerge(base, ours, theirs string) (splices []Splice, ok bool) {
	b, o, t := termLines(base), termLines(ours), termLines(theirs)
	if tooWide(b, o) || tooWide(b, t) {
		return nil, false
	}
	mine, outside := hunks(b, o), hunks(b, t)
	for _, th := range outside {
		for _, oh := range mine {
			if overlaps(th, oh) {
				return nil, false
			}
		}
	}
	offsets := make([]int, len(o)+1)
	for i, line := range o {
		offsets[i+1] = offsets[i] + len([]rune(line))
	}
	for _, th := range outside {
		start := th.b0
		for _, oh := range mine {
			if oh.b1 <= th.b0 && !(oh.b0 == oh.b1 && oh.b0 == th.b0 && th.b0 == th.b1) {
				start += len(oh.lines) - (oh.b1 - oh.b0)
			}
		}
		end := start + th.b1 - th.b0
		if start < 0 || end > len(o) {
			return nil, false
		}
		for k := th.b0; k < th.b1; k++ {
			if o[start+k-th.b0] != b[k] {
				return nil, false
			}
		}
		splices = append(splices, Splice{From: offsets[start], To: offsets[end], Text: strings.Join(th.lines, "")})
	}
	return splices, true
}

// ApplyExternal applies line-aligned splices, sorted and not overlapping, as
// one undo step. The caret, selection and visual anchor stay on the same
// text. An insert session in progress continues as a new undo step.
func (b *Buffer) ApplyExternal(splices []Splice) External {
	var x External
	if len(splices) == 0 {
		return x
	}
	grouping := b.grouping
	b.EndGroup()
	b.snapshot()
	remap := func(p int) int {
		for i := len(splices) - 1; i >= 0; i-- {
			s := splices[i]
			n := len([]rune(s.Text))
			switch {
			case p >= s.To:
				p += n - (s.To - s.From)
			case p > s.From:
				p = s.From + min(p-s.From, n)
			}
		}
		return p
	}
	pos := remap(b.pos)
	mark, markEnd := b.mark, b.markEnd
	if mark >= 0 {
		mark, markEnd = remap(mark), remap(markEnd)
	}
	b.Modal.anchor = remap(b.Modal.anchor)
	oldRunes := b.r
	var out []rune
	prev, shift := 0, 0
	for _, s := range splices {
		out = append(out, oldRunes[prev:s.From]...)
		startLine := strings.Count(string(oldRunes[:s.From]), "\n")
		oldLines := strings.Count(string(oldRunes[s.From:s.To]), "\n")
		newLines := len(termLines(s.Text))
		if s.To > s.From && !strings.HasSuffix(string(oldRunes[s.From:s.To]), "\n") {
			oldLines++
		}
		x.moves = append(x.moves, lineMove{Start: startLine, Old: oldLines, New: newLines})
		x.Touches = append(x.Touches, Touch{Line: startLine + shift, Count: newLines})
		shift += newLines - oldLines
		out = append(out, []rune(s.Text)...)
		prev = s.To
	}
	out = append(out, oldRunes[prev:]...)
	b.r = out
	b.pos = min(pos, len(b.r))
	b.col = b.column()
	if mark >= 0 && markEnd > mark {
		b.mark, b.markEnd = mark, markEnd
	} else {
		b.mark = -1
	}
	if b.Modal.Mode == ModeVisual || b.Modal.Mode == ModeVisualLine {
		b.Modal.RefreshSelection(b)
	}
	if grouping {
		b.BeginGroup()
	}
	return x
}
