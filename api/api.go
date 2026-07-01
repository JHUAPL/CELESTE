package api

import (
	"fmt"

	"HOSTINGPLATFORM/cel/cel"
	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/ui"
)

func New(binPath string) *cel.Context {
	c, err := cel.Open(binPath)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

func Pipe(c *cel.Context, command string) {
	err := ui.ExecuteCommand(c, command)
	if err != nil {
		fmt.Println(err)
		return
	}
}

func Run(c *cel.Context, from, to int, readline bool) {
	defer func() {
		r := recover()
		if r != nil {
			fmt.Println(r)
		}
	}()
}
