package edit

import "testing"

func TestExCommandDropsRange(t *testing.T) {
	cases := []struct {
		cmd    string
		visual bool
		want   string
	}{
		{"w", false, "w"},
		{"'<,'>w", true, "w"},
		{"'<,'>wq", true, "wq"},
		{"'<,'>x", true, "x"},
		{"'<,'>q", true, "q"},
		{"'<,'>q!", true, "q!"},
		{"%w", false, "w"},
		{"1,3wq", false, "wq"},
		{"'<,'>w", false, "'<,'>w"},
		{"template w", false, "template w"},
		{"w!", false, "w!"},
		{"wq!", false, "wq!"},
		{"x!", false, "x!"},
		{"'<,'>w!", true, "w!"},
		{"'<,'>wq!", true, "wq!"},
		{"'<,'>x!", true, "x!"},
		{"%wq!", false, "wq!"},
	}
	for _, c := range cases {
		b := New("a\nb\nc\n")
		m := &Modal{Mode: ModeCommand}
		if c.visual {
			m.searchMode = ModeVisual
		}
		if got := m.submit(b, c.cmd).Cmd; got != c.want {
			t.Errorf("submit(%q) visual=%v = %q, want %q", c.cmd, c.visual, got, c.want)
		}
	}
}

func TestRangeDeleteStillDeletes(t *testing.T) {
	b := New("a\nb\nc\n")
	m := &Modal{Mode: ModeCommand}
	m.submit(b, "1,2d")
	if b.Text() != "c\n" {
		t.Fatalf("1,2d left %q", b.Text())
	}
}
