package ui

import (
	"errors"

	"github.com/gdamore/tcell/v2"

	"HOSTINGPLATFORM/cel/cel"
	"HOSTINGPLATFORM/cel/cel/log"
)

var (
	defStyle     = tcell.StyleDefault.Background(tcell.ColorReset).Foreground(tcell.ColorReset)
	panicsCaught []error

	// All active screens
	Devices []tcell.Screen

	// Scratch string used when connecting via client
	TUIConnect string
)

type Element interface {
	Name() string
	Render() error
	Resize(w, h int)
	Input(tcell.Event) error

	SetUpdate(chan struct{})
	SendUpdate()

	SetScreen(tcell.Screen)
}

// Used in Element
type TUIArea struct {
	W int
	H int
}

func (a *TUIArea) Resize(w, h int) {
	a.W = w
	a.H = h
}

// Common info for each Element
type TUIInfo struct {
	Screen tcell.Screen
	Update chan struct{}

	TUIArea
}

func (t *TUIInfo) SendUpdate() {
	t.Update <- struct{}{}
}

func (t *TUIInfo) SetUpdate(update chan struct{}) {
	t.Update = update
}

func (t *TUIInfo) SetScreen(s tcell.Screen) {
	t.Screen = s
}

func GetElementType(c *cel.Context, elementType string) (Element, error) {
	switch elementType {
	case "blocks":
		return NewTUIBlocks(c), nil
	case "vmmap":
		return NewTUIVmmap(c), nil
	case "logs":
		return NewTUILogs(c), nil
	}
	return nil, errors.New("unknown TUI type: " + elementType)
}

func (t *TUIInfo) Draw(x, y int, style tcell.Style, val string) {
	drawLine(t.Screen, x, y, t.W, t.H, style, val)
}

func TUIStart(dev string, ctx *cel.Context, e Element, done chan struct{}) error {
	// Initialize screen
	tty, err := tcell.NewDevTtyFromDev(dev)
	if err != nil {
		panic(err)
	}

	s, err := tcell.NewTerminfoScreenFromTty(tty)
	if err != nil {
		panic(err)
	}

	e.SetScreen(s)

	// Add ourselves to global list
	Devices = append(Devices, s)

	if err := s.Init(); err != nil {
		panic(err)
	}

	s.SetStyle(defStyle)
	s.EnableMouse()
	s.EnablePaste()
	s.Clear()

	quit := func() {
		maybePanic := recover()
		//log.Info("TUIQuit running for", s)
		TUIQuit(s)
		if maybePanic != nil {
			log.Fatal(maybePanic)
			//panic(maybePanic)
		}
	}
	defer quit()

	e.Resize(s.Size())
	e.Render()

	// Add ourselves to update listeners
	updates := make(chan struct{})
	e.SetUpdate(updates)
	ctx.Listeners = append(ctx.Listeners, e)

	// Poll event
	evChan := make(chan tcell.Event)
	go s.ChannelEvents(evChan, nil)

	for {
		// Update screen
		s.Show()
		// Process event
		select {
		case ev := <-evChan:
			//log.Info("Polling event...")
			switch ev := ev.(type) {
			case *tcell.EventResize:
				// Update screen
				e.Resize(s.Size())
				//log.Info(s, "Rendering from resize event...")
				// Wipe old cells
				s.Clear()
				e.Render()
				s.Show()
			case *tcell.EventKey:
				if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyCtrlC || ev.Rune() == 'q' {
					TUIQuit(s)
					return nil
				} else if ev.Key() == tcell.KeyCtrlL {
					s.Sync()
				} else if ev.Rune() == 'C' || ev.Rune() == 'c' {
					s.Clear()
				} else if ev.Rune() == 'e' {
					go func(c *cel.Context) {
						defer RecoverFromPanic()
						ExecuteCommand(c, "e")
					}(ctx)
				} else {
					e.Input(ev)
				}
			default:
				// log.Info(s, "Passing input", ev, "to", e)
				e.Input(ev)
			}
		case <-done:
			TUIQuit(s)
			return nil
		case <-updates:
			//log.Info("Re-rendering from context update")
			e.Render()
			s.Show()
		}

	}
}

func TUIQuit(s tcell.Screen) {
	if s != nil {
		s.Fini()
		s = nil
	}
}

// NB: The pointer listeners is important, passing a normal slice will
// not get updated values if those are append()'d to the original slice.
// (Since append will update the pointer.)
func BroadcastUpdates(updates chan string, listeners *[]cel.UIListener) {
	for {
		name := <-updates
		// "Fan out"-- thanks Rob Pike
		for _, l := range *listeners {
			if name == "" || l.Name() == name {
				go l.SendUpdate()
			}
		}
	}
}
