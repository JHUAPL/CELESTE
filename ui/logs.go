package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"

	"HOSTINGPLATFORM/cel/cel"
	"HOSTINGPLATFORM/cel/cel/log"
)

// path listing
type TUILogs struct {
	Ctx *cel.Context

	ViewOffset     int
	SelectorOffset int

	// Are we auto-scrolling?
	Following bool

	TUIInfo

	Expanded map[*log.LogItem]struct{}
	LogMap   []*log.LogItem
	Buf      []string

	TotalBlockLen int
}

func NewTUILogs(c *cel.Context) *TUILogs {
	return &TUILogs{
		Ctx:       c,
		Following: true,
		Expanded:  make(map[*log.LogItem]struct{}),
	}
}

func (l *TUILogs) Name() string {
	return "logs"
}

func (l *TUILogs) Render() error {
	// is this terrible
	counter := 0
	buf := []string{}
	logMap := []*log.LogItem{}
	for _, i := range l.Ctx.Log.Items {
		spacing := strings.Repeat(">", len(i.Function)-1)
		e := fmt.Sprintln(spacing, i.Function[len(i.Function)-1])
		buf = append(buf, e)
		logMap = append(logMap, i)
		// only print if expanded
		if _, ok := l.Expanded[i]; ok {
			for _, r := range i.Records {
				l.Ctx.Log.WriterNoColor.Handler().Handle(context.Background(), r)
				e := fmt.Sprintln(spacing, l.Ctx.Log.Scratch.String())
				buf = append(buf, e)
				logMap = append(logMap, i)
				counter++
				l.Ctx.Log.Scratch.Reset()
			}
		}
	}

	// limits on selector
	if l.Following {
		l.SelectorOffset = max(0, len(buf)-1)
	} else {
		l.SelectorOffset = min(len(buf)-1, l.SelectorOffset)
		l.SelectorOffset = max(0, l.SelectorOffset)
	}

	// limits on view
	l.ViewOffset = min(len(buf)-l.H, l.ViewOffset)
	l.ViewOffset = max(0, l.ViewOffset)

	// if our selector is out of range of view
	if l.SelectorOffset < l.ViewOffset {
		l.ViewOffset = l.SelectorOffset
	} else if l.SelectorOffset >= l.ViewOffset+l.H {
		l.ViewOffset = max(0, min(len(buf)-l.H, l.SelectorOffset-(l.H-1)))
	}

	//fmt.Println("viewoffset", l.ViewOffset, "selector", l.SelectorOffset, "H", l.H)
	highlight := tcell.StyleDefault.Background(tcell.ColorDarkBlue).Foreground(tcell.ColorGhostWhite)
	i := 0
	var j string
	for i, j = range buf[l.ViewOffset:] {
		if i+l.ViewOffset == l.SelectorOffset {
			l.Draw(0, i, highlight, j)
		} else {
			l.Draw(0, i, defStyle, j)
		}
	}
	for z := i + 1; z < l.H; z++ {
		l.Draw(0, z, defStyle, " ")
	}
	l.Buf = buf
	l.LogMap = logMap

	if len(l.Buf) == 0 {
		l.Draw(0, 0, defStyle, "No logs yet...")
	}

	return nil
}

func (l *TUILogs) Input(e tcell.Event) error {
	switch ev := e.(type) {
	case *tcell.EventMouse:
		switch ev.Buttons() {
		case tcell.WheelUp:
			l.SelectorOffset--
		case tcell.WheelDown:
			l.SelectorOffset++
		default:
			return nil
		}
	case *tcell.EventKey:
		if ev.Key() == tcell.KeyCtrlD {
			l.SelectorOffset += 10
		} else if ev.Key() == tcell.KeyDown {
			l.SelectorOffset++
		} else if ev.Key() == tcell.KeyCtrlU {
			l.SelectorOffset -= 10
		} else if ev.Key() == tcell.KeyUp {
			l.SelectorOffset--
		} else if ev.Key() == tcell.KeyTab {
			li := l.LogMap[l.SelectorOffset]
			if _, ok := l.Expanded[li]; ok {
				delete(l.Expanded, li)
			} else {
				l.Expanded[li] = struct{}{}
			}
		}
	default:
		return nil
	}
	//log.Info("Viewoffset ==", l.ViewOffset)
	l.Following = l.SelectorOffset == len(l.Buf)-1
	l.Render()
	l.Screen.Show()
	return nil
}
