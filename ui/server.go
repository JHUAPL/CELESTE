package ui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	//"golang.org/x/term"

	"HOSTINGPLATFORM/cel/cel"
	"HOSTINGPLATFORM/cel/cel/config"
	"HOSTINGPLATFORM/cel/cel/log"
)

var (
	Socket string
)

// CreateSocketName formats the socket path for our program. The format is:
//
//	/tmp/cel/<PID>
func CreateSocketName() string {
	pid := strconv.Itoa(os.Getpid())
	socketDir := "/tmp/cel/"
	_, err := os.Stat(socketDir)
	if err != nil && os.IsNotExist(err) {
		if err = os.MkdirAll(socketDir, 0770); err != nil {
			log.Fatal(err)
		}
	} else if err != nil {
		log.Fatal(err)
	}
	return socketDir + pid
}

// goroutine
func Listen(sockAddr string, ctx *cel.Context) {

	// Remove any existing sockets at same address
	if err := os.RemoveAll(sockAddr); err != nil {
		log.Fatal(err)
		return
	}

	// Clean up
	defer os.RemoveAll(sockAddr)

	l, err := net.Listen("unix", sockAddr)
	if err != nil {
		log.Fatal(err)
		return
	}

	// Handle client connections
	for {
		conn, err := l.Accept()
		if err != nil {
			slog.Error("accept error:", "err", err)
			return
		}
		//log.Info("new tui conn:", conn)

		// Get tty and sic the TUI on em
		go func() {

			defer conn.Close()

			// 30 second read deadline
			//_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))

			lim := &io.LimitedReader{
				R: conn,
				N: 256,
			}
			scan := bufio.NewScanner(lim)
			scan.Scan()
			input := scan.Text()
			connectString := string(input)
			//log.Info("parsed message:", connectString)
			splitConnect := strings.Split(connectString, "::")
			if len(splitConnect) != 2 {
				slog.Error("bad connect string:", "connect", connectString)
				return
			}
			socketPath := splitConnect[0]
			tuiType := splitConnect[1]

			done := make(chan struct{})

			go func() {
				for scan.Scan() {
				}
				if err := scan.Err(); err != nil {
					/*
						slog.Error(err)
					*/
					done <- struct{}{}
				}
			}()

			e, err := GetElementType(ctx, tuiType)
			if err != nil {
				slog.Error("err", "err", err)
				return
			}

			err = TUIStart(socketPath, ctx, e, done)
			if err != nil {
				slog.Error("err", "err", err)
			}
		}()
	}

}

func Connect(connectString string) {
	// in format socketpath::type
	splitConnect := strings.Split(connectString, "::")
	if len(splitConnect) != 2 {
		log.Fatal("Bad connect string:", connectString)
	}
	socketPath := splitConnect[0]
	if socketPath == "" {
		log.Fatal("No socket name provided! Can't connect.")
	}
	tuiType := splitConnect[1]

	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	// get tty
	tty, err := os.Readlink("/proc/self/fd/0")
	if err != nil {
		log.Fatal(err)
	}

	// Recover and let us see output
	// This iwll ONLY happen if the panic actually came from the hosting terminal
	defer func() {
		r := recover()
		if r != nil {
			slog.Error("err", r)
			fmt.Print("Press enter to continue...")
			bufio.NewReader(os.Stdin).ReadBytes('\n')
		}
	}()

	msg := tty + "::" + tuiType + "\n"

	n, err := conn.Write([]byte(msg))
	if n != len(msg) {
		log.Fatal("n !=", len(tty))
	}

	if err != nil {
		log.Fatal("Write issue", err)
	}

	// Hold open until socket dies
	blockBuf := make([]byte, 1)
	_, err = conn.Read(blockBuf)
	if err != nil {
		slog.Error("Read issue: closed", "err", err)
	}
}

// https://stackoverflow.com/questions/38554353/how-to-check-if-a-string-only-contains-alphabetic-characters-in-go
var isAlpha = regexp.MustCompile(`^[a-zA-Z]+$`).MatchString

func Spawn(tuiType string) error {
	if !isAlpha(tuiType) {
		return errors.New("Bad tuiType string: " + tuiType)
	}
	spawnCmd := fmt.Sprintf("%s ./celeste -t %s::%s", config.Config.TerminalCommand, Socket, tuiType)
	//log.Info("Spawn command", spawnCmd)
	splitCmd := strings.Split(spawnCmd, " ")
	cmd := exec.Command(splitCmd[0], splitCmd[1:]...)
	return cmd.Run()
}
