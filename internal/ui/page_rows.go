package ui

import "sort"

// Index document coordinates once per wrap. Keep the owner of each spanning
// decoration so a viewport starting in its middle can paint the background.
func (p *Page) indexRows(rows []rendered) {
	var y float32
	for i := range rows {
		row := &rows[i]
		row.top = y
		y += row.before + p.rowHeight(*row)
		row.bottom = y
	}
	for i := 0; i < len(rows); {
		j := i + 1
		if rows[i].quoteLine != 0 {
			for j < len(rows) && rows[j].quoteLine == rows[i].quoteLine {
				j++
			}
			for k := i; k < j; k++ {
				rows[k].quoteStart, rows[k].quoteEnd = i, j-1
			}
		}
		i = j
	}
	for i := 0; i < len(rows); {
		j := i + 1
		switch {
		case rows[i].tableH > 0:
			for j < len(rows) && !rows[j-1].tableEnd {
				j++
			}
		case rows[i].yaml >= 2:
			for j < len(rows) && rows[j].yaml >= 2 {
				j++
			}
		default:
			i++
			continue
		}
		for k := i; k < j; k++ {
			rows[k].cardStart, rows[k].cardEnd = i, j
		}
		i = j
	}
}

func (p *Page) rowAtY(y float32) int {
	return sort.Search(len(p.lines), func(i int) bool { return p.lines[i].bottom > y })
}

func (p *Page) toggleComment(row rendered) {
	p.buf.EndGroup()
	p.buf.Modal.Reset()
	p.buf.Place(row.src-1, 0)
	p.openLine = row.src
	p.expandedComment = row.src
	if row.commentExpanded {
		p.expandedComment = 0
	}
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
	if p.onEdit != nil {
		p.onEdit()
	}
}
