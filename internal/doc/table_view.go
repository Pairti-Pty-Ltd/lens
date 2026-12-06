package doc

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// TableView projects body rows by their source index. Each group matches any
// of its rules; groups normally all have to match.
type TableView struct {
	Groups [][]TableRule
	Any    bool
	Sort   []TableSort
}
type TableRule struct {
	Column int
	Op     string
	Values []string
}
type TableSort struct {
	Column        int
	Numeric, Desc bool
}

// FiltersColumn reports whether any filter group contains a rule for the column.
func (v TableView) FiltersColumn(column int) bool {
	for _, group := range v.Groups {
		for _, rule := range group {
			if rule.Column == column {
				return true
			}
		}
	}
	return false
}

func TableNumber(s string) (float64, bool) {
	v, e := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, e == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}
func TableNumericColumn(rows []Block, c int) bool {
	seen := false
	for _, r := range rows {
		s := strings.TrimSpace(tableValue(r, c))
		if s == "" {
			continue
		}
		digits := strings.TrimLeft(s, "+-")
		if len(digits) > 1 && digits[0] == '0' && digits[1] >= '0' && digits[1] <= '9' {
			return false
		}
		if _, ok := TableNumber(s); !ok {
			return false
		}
		seen = true
	}
	return seen
}
func tableValue(b Block, c int) string {
	if c < 0 || c >= len(b.Cells) {
		return ""
	}
	return b.Cells[c]
}
func (r TableRule) matches(b Block) bool {
	text := strings.ToLower(strings.TrimSpace(tableValue(b, r.Column)))
	switch r.Op {
	case "Blank":
		return text == ""
	case "Not blank":
		return text != ""
	case "One of":
		for _, v := range r.Values {
			if strings.EqualFold(text, v) {
				return true
			}
		}
		return false
	}
	if len(r.Values) == 0 {
		return false
	}
	arg := strings.ToLower(r.Values[0])
	switch r.Op {
	case "Contains":
		return strings.Contains(text, arg)
	case "Does not contain":
		return !strings.Contains(text, arg)
	case "Starts with":
		return strings.HasPrefix(text, arg)
	case "Ends with":
		return strings.HasSuffix(text, arg)
	case "Text equals":
		return text == arg
	case "Text differs":
		return text != arg
	}
	x, ok := TableNumber(text)
	y, valid := TableNumber(arg)
	if !ok || !valid {
		return false
	}
	switch r.Op {
	case "=":
		return x == y
	case "≠":
		return x != y
	case ">":
		return x > y
	case "≥":
		return x >= y
	case "<":
		return x < y
	case "≤":
		return x <= y
	case "Between":
		if len(r.Values) == 2 {
			z, ok := TableNumber(r.Values[1])
			return ok && x >= y && x <= z
		}
	}
	return false
}
func (v TableView) accepts(b Block) bool {
	for _, g := range v.Groups {
		hit := slices.ContainsFunc(g, func(r TableRule) bool { return r.matches(b) })
		if v.Any && hit {
			return true
		}
		if !v.Any && !hit {
			return false
		}
	}
	return !v.Any || len(v.Groups) == 0
}

// Order returns indexes into rows, retaining source order for tied sort keys.
func (v TableView) Order(rows []Block) []int {
	var order []int
	for i, r := range rows {
		if v.accepts(r) {
			order = append(order, i)
		}
	}
	if len(v.Sort) > 0 {
		slices.SortStableFunc(order, func(i, j int) int {
			for _, key := range v.Sort {
				a, b := tableValue(rows[i], key.Column), tableValue(rows[j], key.Column)
				var n int
				if key.Numeric {
					x, xok := TableNumber(a)
					y, yok := TableNumber(b)
					if xok != yok {
						if xok {
							return -1
						}
						return 1
					}
					n = cmp.Compare(x, y)
				} else {
					n = cmp.Compare(strings.ToLower(a), strings.ToLower(b))
				}
				if n != 0 {
					if key.Desc {
						return -n
					}
					return n
				}
			}
			return 0
		})
	}
	return order
}
