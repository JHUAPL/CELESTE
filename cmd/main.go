package main

import (
	"flag"
	"fmt"
	"os"

	"HOSTINGPLATFORM/cel/cel"
	"HOSTINGPLATFORM/cel/cel/config"
	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/ui"
)

func main() {
	err := config.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}
	// tui
	flag.StringVar(&ui.TUIConnect, "t", "", "tui type")
	flag.Parse()

	// If TUI requested, do it
	if ui.TUIConnect != "" {
		ui.Connect(ui.TUIConnect)
		return
	}

	flag.Usage = func() {
		fmt.Println("Usage: ./celeste <binary>")
	}
	args := flag.Args()
	if len(args) != 1 {
		flag.Usage()
		return
	}

	binPath := args[0]
	//log.Debug("Loading file:", binPath)

	c, err := cel.Open(binPath)
	if err != nil {
		log.Fatal(err)
	}

	// Start TUI listener
	sockAddr := ui.CreateSocketName()
	ui.Socket = sockAddr
	go ui.BroadcastUpdates(c.Update, &c.Listeners)
	go ui.Listen(sockAddr, c)
	defer os.RemoveAll(sockAddr)

	ui.StartReadline(c)

}
