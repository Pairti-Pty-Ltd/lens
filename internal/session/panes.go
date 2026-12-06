package session

// Pane is either a view (ID) or a divider with two children. Down stacks its
// children vertically. Fraction is the first child's share of the free space.
type Pane struct {
	ID       int     `json:"id,omitempty"`
	Down     bool    `json:"down,omitempty"`
	Fraction float32 `json:"fraction,omitempty"`
	First    *Pane   `json:"first,omitempty"`
	Second   *Pane   `json:"second,omitempty"`
}

func (p *Pane) Leaves() []int {
	if p.First == nil {
		return []int{p.ID}
	}
	return append(p.First.Leaves(), p.Second.Leaves()...)
}

func (p *Pane) Find(id int) *Pane {
	if p.First == nil {
		if p.ID == id {
			return p
		}
		return nil
	}
	if n := p.First.Find(id); n != nil {
		return n
	}
	return p.Second.Find(id)
}

func (p *Pane) Divide(id int, down, before bool) {
	a, b := *p, Pane{ID: id}
	if before {
		a, b = b, a
	}
	*p = Pane{Down: down, Fraction: 0.5, First: &a, Second: &b}
}

// Remove promotes the sibling subtree and returns the nearest surviving view.
func (p *Pane) Remove(id int) (int, bool) {
	if p.First == nil {
		return 0, false
	}
	for _, side := range []struct{ child, sibling *Pane }{{p.First, p.Second}, {p.Second, p.First}} {
		if side.child.First == nil && side.child.ID == id {
			*p = *side.sibling
			return p.Leaves()[0], true
		}
	}
	if next, ok := p.First.Remove(id); ok {
		return next, true
	}
	return p.Second.Remove(id)
}

type PaneView struct {
	Zoom   string  `json:"zoom,omitempty"`
	Raw    bool    `json:"raw,omitempty"`
	Path   string  `json:"path"`
	Scroll float32 `json:"scroll,omitempty"`
}

// Valid checks a persisted layout before handing it to layout and input code.
func (p *Pane) Valid(views map[int]PaneView) bool {
	seen := map[int]bool{}
	var visit func(*Pane) bool
	visit = func(n *Pane) bool {
		if n == nil {
			return false
		}
		if n.First != nil || n.Second != nil {
			return n.Fraction > 0 && n.Fraction < 1 && visit(n.First) && visit(n.Second)
		}
		_, exists := views[n.ID]
		if !exists || n.ID < 0 || seen[n.ID] {
			return false
		}
		seen[n.ID] = true
		return true
	}
	return visit(p)
}
