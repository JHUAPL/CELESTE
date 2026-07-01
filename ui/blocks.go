package ui

import (
	"github.com/gdamore/tcell/v2"

	//"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel"
)

// path listing
type TUIBlocks struct {
	Ctx        *cel.Context
	ViewOffset int
	TUIInfo
	TUIArea

	TotalBlockLen int
}

func NewTUIBlocks(c *cel.Context) *TUIBlocks {
	return &TUIBlocks{
		Ctx: c,
	}
}

func (l *TUIBlocks) Name() string {
	return "TUI blocks path"
}

func (l *TUIBlocks) Render() error {
	x := 0
	y := 0
	counter := 0
	if len(l.Ctx.Blocks) == 0 {
		drawLine(l.Screen, x, y, l.W, l.H, defStyle, "none :(")
		return nil
	}

	for i := l.ViewOffset; i < len(l.Ctx.Blocks); i++ {
		e := l.Ctx.Blocks[i]

		height := y + counter
		if height >= l.H {
			break
		}

		drawLine(l.Screen, x, height, l.W, l.H, defStyle, e.String())
		counter++

		for _, hw := range e.Entries {
			height := y + counter
			if height >= l.H {
				break
			}
			drawLine(l.Screen, x, height, l.W, l.H, defStyle, "\t<--"+hw.String()+" "+hw.Hash())
			counter++
		}
		for _, hw := range e.Exits {
			height := y + counter
			if height >= l.H {
				break
			}
			drawLine(l.Screen, x, height, l.W, l.H, defStyle, "\t-->"+hw.String()+" "+hw.Hash())
			counter++
		}

	}
	return nil
}

func (l *TUIBlocks) Input(e tcell.Event) error {
	//log.Info("block input:", e, "ViewOffset", l.ViewOffset)
	// Process event

	l.TotalBlockLen = len(l.Ctx.Blocks)
	//log.Info("Got event", e)
	switch ev := e.(type) {
	case *tcell.EventMouse:
		switch ev.Buttons() {
		case tcell.WheelUp:
			l.ViewOffset = max(0, l.ViewOffset-1)
		case tcell.WheelDown:
			l.ViewOffset = min(l.TotalBlockLen-min(l.TotalBlockLen, l.H), l.ViewOffset+1)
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
