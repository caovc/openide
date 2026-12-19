package rcode

import (
	"strings"
	"testing"
)

func TestOperatorBoundaries(t *testing.T) {
	for _, tt := range []struct {
		marked string
		accept bool
	}{
		{"@", true},
		{"结果 <- f(数据@", true},
		{"x @# comment", true},
		{"x #@ comment", false},
		{"x # 说明@", false},
		{"x # 当前\r\n@", true},
		{"\"@\"", false},
		{"\"a\\\"@\nb\"", false},
		{"'one\n@\ntwo'", false},
		{"'one\n# two'@", true},
		{"\x60a#b@\x60", false},
		{"\x60x y\x60@", true},
		{"r\"---(a#\n\"b@)---\"", false},
		{"r\"---(a#\n\"b)---\"@", true},
		{"R'--[title\n# ]--@'", false},
		{"R'--[title\n# ]--'@", true},
		{"'ok' %\"#@% v", false},
		{"'ok' %\"#%@ v", true},
		{"a %%%custom@", false},
		{"x # if 'unterminated\nf(@", true},
		{"# 文本\nx <- '@", false},
		{"{ a = @; b = 2 }", true},
	} {
		before, after, _ := strings.Cut(tt.marked, "@")
		if got := CanInsertOperator(before+after, len(before), len(before)); got != tt.accept {
			t.Errorf("operator at %q = %v", tt.marked, got)
		}
	}
	if CanInsertOperator("x", 2, 2) || CanInsertOperator("x", -1, 1) || CanInsertOperator("x", 1, 0) {
		t.Fatal("invalid range accepted")
	}
}

func TestOperatorGuardAllSelections(t *testing.T) {
	const line = "x = 'y' # comment"
	for _, tt := range []struct {
		points []int
		want   bool
	}{
		{[]int{0, 2, 3, 4, 7, 8}, true},
		{[]int{0, 2, 3, 4, 5, 7}, false},
		{[]int{3, 4, 7, 8, 9}, false},
		{[]int{8, 7}, false},
		{[]int{1, 40}, false},
		{nil, false},
	} {
		points := append([]int(nil), tt.points...)
		for i := range points {
			points[i] += 100
		}
		g := NewOperatorGuard(100, points...)
		g.Line(line)
		if got := g.Allowed(); got != tt.want {
			t.Errorf("range %v = %v", tt.points, got)
		}
	}
	if CanInsertOperator(line, 3, 6) || CanInsertOperator(line, 6, 8) || !CanInsertOperator(line, 4, 7) {
		t.Fatal("partial literal replacement")
	}
}
