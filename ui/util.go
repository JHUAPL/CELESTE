package ui

import (
	"github.com/gdamore/tcell/v2"
)

var (
	Predetermined bool
)

func drawLine(s tcell.Screen, x1, y1, x2, y2 int, style tcell.Style, text string) {
	row := y1
	col := x1
	runeText := []rune(text)
	for _, r := range runeText {
		s.SetContent(col, row, r, nil, style)
		col++
		if col >= x2 {
			row++
			col = x1
		}
		if row > y2 {
			break
		}
	}
	for i := len(runeText); i < x2; i++ {
		s.SetContent(i, row, []rune(" ")[0], nil, style)
	}
}

func RecoverFromPanic() {
	r := recover()
	if r != nil {
		panicsCaught = append(panicsCaught, r.(error))
	}
}
