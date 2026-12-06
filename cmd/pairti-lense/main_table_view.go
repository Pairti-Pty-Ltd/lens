package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gogpu/ui/geometry"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/ui"
)

type tableMenu struct {
	s      *shell
	p      *ui.Page
	t      *ui.TableSelection
	col    int
	anchor geometry.Rect
}
type tableChoice struct {
	label string
	run   func()
}

func (m tableMenu) choose(title string, options []tableChoice) {
	hits := make([]ui.PaletteHit, len(options))
	for i, o := range options {
		hits[i] = ui.PaletteHit{Title: o.label, Rel: title, Path: strconv.Itoa(i)}
	}
	m.s.palette.Choose(title, m.anchor, hits, func(h ui.PaletteHit) {
		i, e := strconv.Atoi(h.Path)
		if e == nil && i >= 0 && i < len(options) {
			options[i].run()
		}
	})
	m.s.redraw()
}
func (m tableMenu) apply(v doc.TableView) { m.p.ApplyTableView(m.t, v); m.s.redraw() }
func (m tableMenu) prompt(label string, submit func(string)) {
	m.s.rename.Prompt(label, "", submit)
	if m.s.menuContext != nil {
		m.s.menuContext.RequestFocus(m.s.rename.Field())
	}
	m.s.redraw()
}
func (m tableMenu) header(col int) string {
	if col >= 0 && col < len(m.t.Headers) && m.t.Headers[col] != "" {
		return m.t.Headers[col]
	}
	return fmt.Sprintf("Column %d", col+1)
}
func (m tableMenu) sortKey(desc, num bool) {
	v := m.t.View
	key := doc.TableSort{Column: m.col, Desc: desc, Numeric: num}
	i := slices.IndexFunc(v.Sort, func(k doc.TableSort) bool { return k.Column == m.col })
	if i < 0 {
		v.Sort = append(v.Sort, key)
	} else {
		v.Sort[i] = key
	}
	m.apply(v)
}
func (m tableMenu) show() {
	num := doc.TableNumericColumn(m.t.Rows, m.col)
	asc, desc := "Sort A to Z", "Sort Z to A"
	if num {
		asc, desc = "Sort smallest first", "Sort largest first"
	}
	v := m.t.View
	opts := []tableChoice{{asc, func() { m.sortKey(false, num) }}, {desc, func() { m.sortKey(true, num) }}, {"Filter by value…", m.values}, {"Text filter…", func() { m.operators(false) }}, {"Number filter…", func() { m.operators(true) }}, {"Blank or not blank…", func() {
		m.choose("Empty cells", []tableChoice{{"Blank", func() { m.rule(doc.TableRule{Column: m.col, Op: "Blank"}) }}, {"Not blank", func() { m.rule(doc.TableRule{Column: m.col, Op: "Not blank"}) }}})
	}}, {"Sort type…", func() {
		m.choose("Sort this column", []tableChoice{{"Text A to Z", func() { m.sortKey(false, false) }}, {"Text Z to A", func() { m.sortKey(true, false) }}, {"Number ascending", func() { m.sortKey(false, true) }}, {"Number descending", func() { m.sortKey(true, true) }}})
	}}}
	if len(v.Groups)+len(v.Sort) > 0 {
		opts = append(opts, tableChoice{"Review rules and sort order…", m.review}, tableChoice{"Apply to Markdown…", m.confirmApply}, tableChoice{"Clear view", func() { m.apply(doc.TableView{}) }})
	}
	opts = append(opts, tableChoice{"Save named view…", m.save}, tableChoice{"Load named view…", m.load}, tableChoice{"Save visible table as Markdown…", m.export})
	m.choose(fmt.Sprintf("%s · %d of %d rows", m.header(m.col), m.t.Visible(), len(m.t.Rows)), opts)
}
func (m tableMenu) operators(number bool) {
	ops := []string{"Contains", "Does not contain", "Starts with", "Ends with", "Text equals", "Text differs"}
	if number {
		ops = []string{"=", "≠", ">", "≥", "<", "≤", "Between"}
	}
	var opts []tableChoice
	for _, op := range ops {
		opts = append(opts, tableChoice{op, func() {
			label := m.header(m.col) + " · " + op
			if op == "Between" {
				label += " · lower bound"
			}
			m.prompt(label, func(a string) {
				x, ok := doc.TableNumber(a)
				if number && !ok {
					m.s.showMessage("Enter a finite number")
					return
				}
				rule := doc.TableRule{Column: m.col, Op: op, Values: []string{a}}
				if op != "Between" {
					m.rule(rule)
					return
				}
				m.prompt("Between · upper bound (inclusive)", func(b string) {
					y, ok := doc.TableNumber(b)
					if !ok || y < x {
						m.s.showMessage("Upper bound must be a number at least as large as the lower bound")
						return
					}
					rule.Values = append(rule.Values, b)
					m.rule(rule)
				})
			})
		}})
	}
	m.choose("Choose comparison", opts)
}
func (m tableMenu) rule(rule doc.TableRule) {
	v := m.t.View
	add := func() { v.Groups = append(v.Groups, []doc.TableRule{rule}); m.apply(v) }
	if len(v.Groups) == 0 {
		add()
		return
	}
	m.choose("Combine with existing filters", []tableChoice{{"AND · require this rule", func() {
		if v.Any {
			var group []doc.TableRule
			for _, g := range v.Groups {
				group = append(group, g...)
			}
			v.Groups = [][]doc.TableRule{group}
			v.Any = false
		}
		add()
	}}, {"OR · alternative in last group", func() { i := len(v.Groups) - 1; v.Groups[i] = append(v.Groups[i], rule); m.apply(v) }}})
}
func (m tableMenu) values() {
	var values []string
	for _, r := range m.t.Rows {
		v := ""
		if m.col < len(r.Cells) {
			v = r.Cells[m.col]
		}
		values = append(values, v)
	}
	slices.Sort(values)
	values = slices.Compact(values)
	selected := make([]bool, len(values))
	title := "Search values · " + m.header(m.col)
	hits := []ui.PaletteHit{{Title: "Apply selected values"}}
	for i, value := range values {
		label := value
		if label == "" {
			label = "(Blank)"
		}
		hits = append(hits, ui.PaletteHit{Title: label, Checked: &selected[i]})
	}
	m.s.palette.Choose(title, m.anchor, hits, func(ui.PaletteHit) {
		var picked []string
		for i, value := range values {
			if selected[i] {
				picked = append(picked, value)
			}
		}
		m.rule(doc.TableRule{Column: m.col, Op: "One of", Values: picked})
	})
	m.s.redraw()
}
func (m tableMenu) review() {
	v := m.t.View
	var opts []tableChoice
	if len(v.Groups) > 1 {
		label := "Match any group"
		if v.Any {
			label = "Match all groups"
		}
		opts = append(opts, tableChoice{label, func() { v.Any = !v.Any; m.apply(v) }})
	}
	for i, g := range v.Groups {
		for j, r := range g {
			connector := "AND"
			if j > 0 || v.Any {
				connector = "OR"
			}
			if i == 0 && j == 0 {
				connector = "Where"
			}
			label := fmt.Sprintf("%s (%d) %s %s %s", connector, i+1, m.header(r.Column), r.Op, strings.Join(r.Values, ", "))
			opts = append(opts, tableChoice{label, func() {
				v.Groups[i] = slices.Delete(v.Groups[i], j, j+1)
				if len(v.Groups[i]) == 0 {
					v.Groups = slices.Delete(v.Groups, i, i+1)
				}
				m.apply(v)
			}})
		}
	}
	for i, k := range v.Sort {
		direction := "ascending"
		if k.Desc {
			direction = "descending"
		}
		opts = append(opts, tableChoice{fmt.Sprintf("Sort %d · %s %s", i+1, m.header(k.Column), direction), func() { v.Sort = slices.Delete(v.Sort, i, i+1); m.apply(v) }})
	}
	m.choose("Select a rule or sort key to remove it", opts)
}
func (m tableMenu) save() {
	m.prompt("Name this table view", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if err := writeTablePreset(m.t.Key, name, m.t.View); err != nil {
			m.s.fileError(err)
		}
	})
}
func (m tableMenu) load() {
	saved, err := readTablePresets(m.t.Key)
	if err != nil {
		m.s.fileError(err)
		return
	}
	var opts []tableChoice
	for name, v := range saved {
		opts = append(opts, tableChoice{name, func() { m.apply(v) }})
	}
	slices.SortFunc(opts, func(a, b tableChoice) int { return strings.Compare(a.label, b.label) })
	if len(opts) == 0 {
		m.s.showMessage("No saved views for this table")
		return
	}
	m.choose("Saved table views", opts)
}
func (m tableMenu) confirmApply() {
	buf := m.p.Buffer()
	if buf == nil {
		return
	}
	revision := buf.Revision()
	label := fmt.Sprintf("Save %d of %d rows to this document?", m.t.Visible(), len(m.t.Rows))
	m.choose(label, []tableChoice{{"Cancel", func() {}}, {"Apply and save", func() {
		if m.s.buf != buf || m.p.Buffer() != buf || buf.Revision() != revision || m.s.docPath != m.t.Path {
			m.s.showMessage("Document changed. Reopen the table view and try again.")
			return
		}
		if err := m.p.WriteTableView(m.t); err != nil {
			m.s.fileError(err)
			return
		}
		m.s.saveDoc()
		m.s.redraw()
	}}})
}

func (m tableMenu) export() {
	text, err := m.p.VisibleMarkdown(m.t)
	if err != nil {
		m.s.fileError(err)
		return
	}
	m.prompt("New Markdown filename", func(name string) {
		if err := saveTableCopy(m.t.Path, name, text); err != nil {
			m.s.fileError(err)
		}
	})
}

func tableCopyName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return "", fmt.Errorf("enter a filename without folders")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".md") {
		name += ".md"
	}
	return name, nil
}
