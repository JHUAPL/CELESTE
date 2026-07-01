package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"github.com/chzyer/readline"
	"github.com/mattn/go-shellwords"

	"HOSTINGPLATFORM/cel/cel"
	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
	"HOSTINGPLATFORM/cel/cel/yices"
)

type Command struct {
	Name         string
	Description  string
	Options      []string
	Example      string
	Arguments    string
	OptionalArgs bool
	Function     func(c *cel.Context, args []string) error
	SubCommands  []*Command
}

func (c *Command) String() string {
	var cStr strings.Builder
	cStr.WriteString(log.Au.Bold(c.Name).String())
	if c.Description != "" {
		cStr.WriteString(": " + c.Description)
	}
	if c.Arguments != "" {
		cStr.WriteString(" (" + c.Name + " " + c.Arguments)
		if c.Example != "" {
			cStr.WriteString(", e.g., " + c.Example + ")")
		} else {
			cStr.WriteString(")")
		}
	}
	return cStr.String()
}

var (
	commands = []*Command{}
)

func init() {
	commands = []*Command{
		{
			Name:        "binary",
			Description: "executable info",
			Function: func(c *cel.Context, args []string) error {
				fmt.Println("Entrypoint:", c.Machine.Binary.Info().Entry)
				c.Machine.DumpPages()
				return nil
			},
			SubCommands: []*Command{
				{
					Name:        "blocks",
					Description: "dump blocks",
					Function: func(c *cel.Context, args []string) error {
						pcode.DumpBlocksSummary(c.Blocks)
						return nil
					},
				},
				{
					Name:         "cfg",
					Description:  "dump cfg ascii art",
					Arguments:    "starting point",
					OptionalArgs: true,
					Function: func(c *cel.Context, args []string) error {
						addr := uint(c.Machine.Binary.Info().Entry + c.Machine.Binary.Info().Base)
						if len(args) == 1 {
							command := args[0][2:]
							addrUint, err := strconv.ParseUint(command, 16, 64)
							if err != nil {
								return err
							}
							addr = uint(addrUint)
						}
						b, err := c.FindBlock(uint(addr))
						if err != nil {
							return err
						}
						c.Machine.DumpCFGFrom(b, 60)
						return nil
					},
				},
				{
					Name:        "lift",
					Description: "lift a page into CFG. With no args lift entrypoint",
					Function: func(c *cel.Context, args []string) error {
						addr := uint(c.Machine.Binary.Info().EntryPlusBase())
						if len(args) == 1 {
							command := args[0][2:]
							addrUint, err := strconv.ParseUint(command, 16, 64)
							if err != nil {
								return err
							}
							addr = uint(addrUint)

						}
						// without argument, lift entrypoint
						return c.Lift(addr)
					},
				},
				{
					Name:        "symbol",
					Description: "resolve symbol",
					Arguments:   "name",
					Function: func(c *cel.Context, args []string) error {
						fmt.Println("is this a symbol???")
						return nil
					},
				},
			},
		},
		{
			Name:        "debugger",
			Description: "concrete execution",
			SubCommands: []*Command{
				{
					Name:        "break",
					Description: "breakpoint",
					Arguments:   "addr",
					Function: func(c *cel.Context, args []string) error {
						command := args[0][2:]
						bp, err := strconv.ParseUint(command, 16, 64)
						if err != nil {
							return err
						} else {
							c.Machine.Breakpoints = append(c.Machine.Breakpoints, uint(bp))
						}
						return nil
					},
				},
				{
					Name:        "step",
					Description: "step instruction",
					Function: func(c *cel.Context, args []string) error {
						return c.Machine.Step()
					},
				},
				{
					Name:        "next",
					Description: "until next program counter or jump (go over calls)",
					Function: func(c *cel.Context, args []string) error {
						return errors.New("TODO")
					},
				},
				{
					Name:        "until",
					Description: "until some condition",
					Function: func(c *cel.Context, args []string) error {
						return errors.New("TODO")
					},
				},
				{
					Name:        "continue",
					Description: "run it up",
					Function: func(c *cel.Context, args []string) error {
						return c.Machine.Continue()
					},
				},
			},
		},
		{
			Name:        "mem",
			Description: "memory operations",
			SubCommands: []*Command{
				{
					Name:        "args",
					Description: "arguments to program",
					Function: func(c *cel.Context, args []string) error {
						if c.Solution == nil {
							return errors.New("no solution found")
						}
						out := c.Solution.InitialOpaque[0].Inputs[1].Value
						fmt.Println(cel.HexBytes(out))
						return nil
					},
				},
				{
					Name:        "examine",
					Description: "hex dump",
					Function: func(c *cel.Context, args []string) error {
						if len(args) == 0 {
							//log.Info("my stack pointer", c.Machine.SlaSymbols.Sp.Name)
							addr := cel.BtoI(c.Machine.GetReg(&c.Machine.SlaSymbols.Sp))
							//log.Info("aaddr:", addr, synth.Hex(addr))
							addr -= (addr % 16)
							d, err := c.Machine.Fetch(addr, 0x100)
							if err != nil {
								return err
							}
							return c.Solution.DisplayMemory(addr, d, 16, cel.MEM_ALL)
						}
						if len(args[0]) > 0 && len(args[0]) > 2 && args[0][:2] == "0x" {
							addrString := args[0][2:]
							addr, err := strconv.ParseUint(addrString, 16, 64)
							if err != nil {
								return err
							}
							size := 16 * 16
							if len(args) > 1 {
								size, err = strconv.Atoi(args[1])
								if err != nil {
									return err
								}
							}
							data, err := c.Machine.Fetch(uint(addr), uint(size))
							if err != nil {
								return err
							}
							return c.Solution.DisplayMemory(uint(addr), data, 16, cel.MEM_ALL)
						}

						return errors.New("unsupported format string")
					},
				},
			},
		},
		{
			Name:        "help",
			Description: "print command help",
			Function: func(c *cel.Context, args []string) error {
				var cmd strings.Builder
				for _, a := range args {
					cmd.WriteString(a + " ")
				}
				cmd.WriteString("?")
				return ExecuteCommand(c, cmd.String())
			},
		},
		{
			Name:        "model",
			Description: "symbolic model",
			SubCommands: []*Command{
				{
					Name: "dump",
					Function: func(c *cel.Context, args []string) error {
						// XXX this contains a mem leak!
						m, err := c.Solution.Solver.Sat()
						if err != nil {
							return err
						}
						// XXX add optional arg handling? maybe like arg:o
						if len(args) > 0 {
							for l := range strings.SplitSeq(yices.ModelToString(*m, 1000, 1000, 1), "\n") {
								if strings.Contains(l, args[0]) {
									fmt.Println(l)
								}
							}
						} else {
							fmt.Println(yices.ModelToString(*m, 1000, 1000, 1))
						}
						c.Solution.Solver.CloseModel(m)
						return nil
					},
				},
				{
					Name: "unsat-core",
					Function: func(c *cel.Context, args []string) error {
						//return c.DumpUnsatCore()
						return nil
					},
				},
			},
		},
		{
			Name: "path",
			Function: func(c *cel.Context, args []string) error {
				if c.Solution == nil {
					return errors.New("no solution found")
				}
				c.Solution.Graph.Dump()
				return nil
			},
			SubCommands: []*Command{
				{
					Name:        "find",
					Description: "Search for a path between two addresses",
					Example:     "path find 0x1011d9 0x101213",
					Arguments:   "source dest",
					Function:    commandPath,
				},
				{
					Name:        "history",
					Description: "path functions",
					Function: func(c *cel.Context, args []string) error {
						fmt.Println("HistoryTree:", c.HistoryTree)
						fmt.Println("Tried paths:", c.TriedPaths)
						return nil
					},
				},
				{
					Name:        "explore",
					Description: "find satisfiable state",
					Function: func(c *cel.Context, args []string) error {
						s, err := c.Explore()
						c.Solution = s
						return err
					},
				},
				{
					Name:        "draw",
					Description: "output graphviz file",
					Arguments:   "output",
					Function: func(c *cel.Context, args []string) error {
						if c.Solution == nil {
							return errors.New("no solution found")
						}
						return cel.DrawBlockGraph(args[0], c.Blocks, c.Solution.Path)
					},
				},
			},
		},
		{
			Name:        "tui",
			Description: "tui operations",
			SubCommands: []*Command{
				{
					Name:        "spawn",
					Description: "launch view",
					Arguments:   "view-name",
					Function: func(c *cel.Context, args []string) error {
						return Spawn(args[0])
					},
				},
			},
		},
		{
			Name:        "internal",
			Description: "internal functions for debugging celeste",
			SubCommands: []*Command{
				{
					Name:        "log",
					Description: "dump logs",
					Function: func(c *cel.Context, args []string) error {
						c.Log.DumpLogs()
						return nil
					},
				},
			},
		},
		{
			Name:        "quit",
			Description: "quit",
			Function: func(c *cel.Context, args []string) error {
				os.Exit(0)
				return nil
			},
		},
	}
}

func commandPath(c *cel.Context, args []string) error {
	goalAddr, err := strconv.ParseUint(args[0][2:], 16, 64)
	if err != nil {
		return err
	}

	startAddr, err := strconv.ParseUint(args[1][2:], 16, 64)
	if err != nil {
		return err
	}

	c.EntryBlock, c.GoalBlock, err = c.PathEnds(int(goalAddr), int(startAddr))
	if err != nil {
		return err
	}

	return nil
}

func GetCommandInTree(commandTree []*Command, arg string) []*Command {
	cmds := []*Command{}
	for _, c := range commandTree {
		if strings.HasPrefix(c.Name, arg) {
			cmds = append(cmds, c)
		}
	}
	return cmds
}

func FindCommand(line string) ([]*Command, string, []string, bool) {
	args, err := shellwords.Parse(string(line))
	if err != nil {
		fmt.Println(err)
		return nil, "", nil, false
	}
	stringIndex := 0
	stringLine := strings.Clone(line)
	// find subcommands
	if len(args) > 0 {
		commandTree := commands
		var cmds []*Command
		for i, a := range args {
			strFound := strings.Index(stringLine, a)
			stringIndex += strFound
			stringLine = stringLine[strFound:]
			cmds = GetCommandInTree(commandTree, a)
			if len(cmds) != 1 {
				return cmds, a, args[i+1:], false
			}
			if len(cmds[0].SubCommands) > 0 {
				if i == len(args)-1 {
					//log.Info("name:", a, cmds[0].Name, stringIndex, len(a), len(line))
					// If space at end
					if stringIndex+len(a) < len(line) {
						return cmds[0].SubCommands, a, args[i:], true
					} else {
						return cmds, a, args[i:], true
					}
				} else {
					commandTree = cmds[0].SubCommands
				}
			} else {
				// XXX completer on options?
				return cmds, a, args[i+1:], false
			}
		}
		return cmds, "", args, false
	}
	return commands, "", args, false
}

func GetCommand(line string) (*Command, []string, string, error) {
	cmds, last, args, _ := FindCommand(line)
	if len(cmds) == 0 {
		prevCmds, _, _, _ := FindCommand(strings.TrimSpace(strings.ReplaceAll(line, "help", "")))
		prevCmd := &Command{SubCommands: commands}
		if len(prevCmds) == 0 {
			prevCmd = nil
		} else if len(prevCmds) == 1 {
			prevCmd = prevCmds[0]
		}
		if last == "-h" || last == "--help" || last == "-help" || last == "?" {
			return GetCommand(strings.Replace(line, last, "help", 1))
		}
		return prevCmd, args, last, errors.New("command not found: " + last)
	}
	if len(cmds) > 1 {
		return nil, args, last, errors.New("ambiguous command prefix (try tab complete): " + last)
	}
	return cmds[0], args, last, nil
}

type ReadlineAutocomplete struct{}

func (r *ReadlineAutocomplete) Do(line []rune, pos int) ([][]rune, int) {
	cmds, last, _, sub := FindCommand(string(line))
	if len(cmds) == 0 {
		return nil, -1
	}
	runesOut := [][]rune{}
	for _, c := range cmds {
		var rs []rune
		//log.Info("X line:"+string(line)+"X", "sub", sub)
		if sub && len(line) > 0 && line[len(line)-1] != ' ' {
			rs = []rune(strings.TrimPrefix(c.Name, last) + " ")
		} else {
			rs = []rune(strings.TrimPrefix(c.Name, last))
		}
		runesOut = append(runesOut, rs)
	}
	//log.Info("runesout:", runesOut, "pos", pos, "lastindex", strings.LastIndex(string(line), " "), "last", last)
	// Remove spaces at start of line
	spaceOffset := strings.LastIndex(string(line), " ")
	if spaceOffset > -1 {
		pos -= spaceOffset + 1
	}
	return runesOut, pos
}

func ExecuteCommand(c *cel.Context, line string) error {
	//log.Debug(log.ALWAYS, "Executing command:", line)

	trimmed := strings.TrimSpace(line)
	help := false
	args := []string{}
	cmd := &Command{SubCommands: commands}
	var last string
	var err error

	// Handle help (either help or ?, don't you hate it when you can only use one)
	if len(trimmed) > 0 {
		if trimmed[len(trimmed)-1] == '?' {
			line = strings.TrimSpace(strings.TrimRight(trimmed, "?"))
			trimmed = strings.Trim(trimmed, "?")
			help = true
		}
		if len(trimmed) > 0 {
			cmd, args, last, err = GetCommand(line)
			if err != nil {
				if last == "help" {
					help = true
					if cmd == nil {
						cmd = &Command{SubCommands: commands}
					}
				} else {
					return err
				}
			}
		}
	}

	if help || len(trimmed) == 0 || cmd.Function == nil {
		space := 0
		if cmd.Name != "" {
			fmt.Println(cmd)
			space = 2
		}
		for _, cm := range cmd.SubCommands {
			for i := 0; i < space; i++ {
				fmt.Print(" ")
			}
			fmt.Println(cm)
		}
		return nil
	}

	if cmd.Arguments != "" {
		exmArgs, err := shellwords.Parse(string(cmd.Arguments))
		if err != nil {
			fmt.Println(err)
		} else {
			if !cmd.OptionalArgs && len(args) != len(exmArgs) {
				return fmt.Errorf("incorrect number of arguments for %s (%d passed, need %d): %s", cmd.Name, len(args), len(exmArgs), cmd.Arguments)
			} else if len(args) != len(exmArgs) {
				// If optional, fill with empty strings
				emptyArgs := make([]string, len(exmArgs))
				copy(emptyArgs, args)
				args = emptyArgs
			}
		}
	}
	return cmd.Function(c, args)
}

func StartReadline(c *cel.Context) {
	l, err := readline.NewEx(&readline.Config{
		Prompt:          "cel> ",
		AutoComplete:    &ReadlineAutocomplete{},
		HistoryFile:     "./cel.history",
		InterruptPrompt: "^C",
		EOFPrompt:       "quit",
		FuncFilterInputRune: func(r rune) (rune, bool) {
			// XXX process bindings here to do spawn whatever
			//log.Info("rune:", r, int(r))
			/*
				switch r {
				case 5:
					err := ExecuteCommand(c, "tui spawn blocks")
					if err != nil {
						log.Fail(err)
					}
				}
			*/
			return r, true
		},
		HistorySearchFold: true,
	})
	if err != nil {
		panic(err)
	}
	//defer l.Close()
	//l.CaptureExitSignal()
	/*
		i, err := os.Open("celeste.init")
		if err == nil {
			defer i.Close()
			scanner := bufio.NewScanner(i)
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if len(line) > 0 && line[0] == '#' {
					continue
				}
				err := c.ExecuteCommand(line)
				if err != nil {
					log.Fail(err)
				}
			}

			if err := scanner.Err(); err != nil {
				log.Fail(err)
			}
		} else {
			log.Debug("No celeste.init file found")
		}
	*/

	var prevLine string
	for {

		line, err := l.Readline()
		if err == readline.ErrInterrupt {
			continue
		} else if err == io.EOF {
			break
		}

		ctx, cancel := context.WithCancel(context.Background())
		c.Context = ctx
		go func() {
			s := make(chan os.Signal, 1)
			signal.Notify(s, os.Interrupt)
			select {
			case <-s:
				c.Log.Debug("caught interrupt!")
				cancel()
			case <-ctx.Done():
			}
		}()

		line = strings.TrimSpace(line)
		if len(line) > 0 && line[0] == '#' {
			cancel()
			continue
		}

		if len(strings.TrimSpace(line)) == 0 {
			if len(strings.TrimSpace(prevLine)) == 0 {
				cancel()
				continue
			}
			line = prevLine
		}

		err = ExecuteCommand(c, line)
		if err != nil {
			prefix := log.Au.BrightRed("FAIL").String()
			fmt.Println(prefix, err.Error())
		}
		cancel()
		prevLine = line
	}
}
