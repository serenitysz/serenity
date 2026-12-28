package sample

import "strings"

type point struct{ x, y int }

func (p point) IsZero() bool { return p == point{} }

func wrong(a, b point, x int, names []string, bits uint8) bool {
	if a.x == a.x && b.y != b.y { // want `== has the same operand twice; one of them should be something else` `!= has the same operand twice; one of them should be something else`
		return x < x // want `< has the same operand twice; one of them should be something else`
	}

	if a.IsZero() || b.IsZero() || a.IsZero() { // want `|| has the same operand twice; one of them should be something else`
		return x-x == 0 // want `- has the same operand twice; one of them should be something else`
	}

	if len(names) >= len(names) { // want `>= has the same operand twice; one of them should be something else`
		return bits&bits == 1 // want `& has the same operand twice; one of them should be something else`
	}

	return names[0] == names[0] && strings.ToLower(names[1]) == strings.ToLower(names[1]) // want `== has the same operand twice; one of them should be something else` `== has the same operand twice; one of them should be something else`
}
