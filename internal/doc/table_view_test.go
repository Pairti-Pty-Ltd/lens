package doc

import (
	"slices"
	"testing"
)

func TestTableViewComparisons(t *testing.T) {
	for _, tc := range []struct {
		op, cell string
		args     []string
		want     bool
	}{
		{"Contains", "Approved", []string{"PROV"}, true}, {"Does not contain", "Approved", []string{"pro"}, false}, {"Starts with", "East", []string{"ea"}, true}, {"Ends with", "East", []string{"ST"}, true}, {"Text equals", "01", []string{"1"}, false}, {"Text differs", "A", []string{"b"}, true}, {"Blank", "  ", nil, true}, {"Not blank", "0", nil, true}, {"One of", "", []string{"", "a"}, true},
		{">", "10", []string{"2"}, true}, {"≥", "2", []string{"2"}, true}, {"<", "-1", []string{"0"}, true}, {"≤", "0", []string{"0"}, true}, {"=", "2.00", []string{"2"}, true}, {"≠", "TBD", []string{"2"}, false}, {"Between", "5", []string{"5", "8"}, true}, {"Between", "8", []string{"5", "8"}, true}, {"Between", "", []string{"0", "1"}, false},
	} {
		if got := (TableRule{0, tc.op, tc.args}).matches(Block{Cells: []string{tc.cell}}); got != tc.want {
			t.Errorf("%s %s %v: %t", tc.cell, tc.op, tc.args, got)
		}
	}
	rows := []Block{{Cells: []string{"B", "2"}}, {Cells: []string{"A", "10"}}, {Cells: []string{"A", "2"}}, {Cells: []string{"A", "2"}}, {Cells: []string{"C", "TBD"}}}
	view := TableView{Groups: [][]TableRule{{{0, "Text equals", []string{"a"}}, {0, "Text equals", []string{"b"}}}, {{1, "≤", []string{"10"}}}}, Sort: []TableSort{{Column: 0}, {Column: 1, Numeric: true}}}
	if got := view.Order(rows); !slices.Equal(got, []int{2, 3, 1, 0}) {
		t.Fatal(got)
	}
	if TableNumericColumn([]Block{{Cells: []string{"0012"}}}, 0) {
		t.Fatal("leading zero identifier")
	}
}
