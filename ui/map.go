package ui

import (
	"github.com/gdamore/tcell/v2"

	//"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel"
)

// path listing
type TUIVmmap struct {
	Ctx        *cel.Context
	ViewOffset int
	TUIInfo
	TUIArea

	TotalBlockLen int
}

func NewTUIVmmap(c *cel.Context) *TUIVmmap {
	return &TUIVmmap{
		Ctx: c,
	}
}

func (l *TUIVmmap) Name() string {
	return "TUI blocks path"
}

func (l *TUIVmmap) Render() error {
	x := 0
	y := 0
	counter := 0
	mp := l.Ctx.Machine.Pages

	if len(mp) == 0 {
		drawLine(l.Screen, x, y, l.W, l.H, defStyle, "none :(")
		return nil
	}

	for i := l.ViewOffset; i < len(mp); i++ {
		e := mp[i]

		height := y + counter
		if height >= l.H {
			break
		}
		drawLine(l.Screen, x, height, l.W, l.H, defStyle, e.String())
		counter++
	}

	return nil
}

func (l *TUIVmmap) Input(e tcell.Event) error {
	//log.Info("block input:", e, "ViewOffset", l.ViewOffset)
	// Process event
	l.TotalBlockLen = len(l.Ctx.Blocks)
	totalBlockLen := 0
	//log.Info("Got event", e)
	switch ev := e.(type) {
	case *tcell.EventMouse:
		switch ev.Buttons() {
		case tcell.WheelUp:
			l.ViewOffset = max(0, l.ViewOffset-1)
		case tcell.WheelDown:
			l.ViewOffset = min(totalBlockLen-min(totalBlockLen, l.H), l.ViewOffset+1)
		default:
			return nil
		}
	case *tcell.EventKey:
		//log.Info("Got eventkey", e)
		if ev.Rune() == 'p' {
			panic("lol panic")
		}
	default:
		return nil
	}
	//log.Info("Viewoffset ==", l.ViewOffset)
	l.Render()
	l.Screen.Show()
	return nil
}
