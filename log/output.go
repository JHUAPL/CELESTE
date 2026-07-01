package log

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/logrusorgru/aurora"

	"gitlab.com/greyxor/slogor"
)

var (
	Logger     *log.Logger
	Au         aurora.Aurora
	LogCounter int
	LogMutex   = &sync.Mutex{}
)

// A package init function to avoid calling a nil logger.
func init() {
	Au = aurora.NewAurora(os.Getenv("NO_COLOR") == "")
	Logger = log.New(os.Stdout, "", 0)
}

func New(out io.Writer, prefix string, flag int) *log.Logger {
	return log.New(out, prefix, flag)
}

func Time(t time.Time) string {
	return t.Format("03:04:05 PM")
}

func Fatal(a ...any) {
	prefix := Au.BrightRed("FAIL").String()
	fmt.Println([]any{prefix, a}...)
	panic(errors.New("fatal"))
}

// sprint with newlines :)
func Sprint(a ...any) string {
	s := fmt.Sprintln(a...)
	return s[:len(s)-1]
}

type LogWriter struct {
	Log     *Log
	Handler *slog.Logger
	Count   int
}

func (lw *LogWriter) Enabled(context.Context, slog.Level) bool {
	return true
}

func TrimFuncName(funcName string) string {
	if strings.Contains(funcName, ".") {
		split := strings.Split(funcName, ".")
		return split[len(split)-1]
	}
	return funcName
}

func (lw *LogWriter) Handle(ctx context.Context, rec slog.Record) error {
	if rec.Level >= logLevelSetter.Level() {
		lw.Log.mutex.Lock()
		currFun := lw.Log.Current.Function
		lw.Log.mutex.Unlock()
		funcs := []string{}
		for _, f := range currFun {
			funcs = append(funcs, TrimFuncName(f))
		}
		prefix := Au.Gray(15, fmt.Sprint(fmt.Sprintf("%d: ", lw.Count), strings.Join(funcs, "/"), ": ")).String()
		rec.Message = prefix + rec.Message
		slog.Default().Handler().Handle(ctx, rec)
	}
	lw.Log.Add(rec)
	return nil
}

func (lw *LogWriter) WithAttrs(attrs []slog.Attr) slog.Handler {
	return lw
}

func (lw *LogWriter) WithGroup(name string) slog.Handler {
	return lw
}

func NewLogWriter(l *Log) slog.Handler {
	LogMutex.Lock()
	lw := &LogWriter{
		Log:   l,
		Count: LogCounter,
	}
	LogCounter++
	LogMutex.Unlock()
	return lw
}

type Log struct {
	mutex *sync.Mutex

	*slog.Logger
	Current *LogItem
	Items   []*LogItem

	Scratch       bytes.Buffer
	Writer        *slog.Logger
	WriterNoColor *slog.Logger
}

type LogItem struct {
	Function []string
	Records  []slog.Record
}

var logLevel = flag.String("log", "error", "log level to print")
var logLevelSetter = new(slog.LevelVar)

func init() {
	logLevelSetter.Set(slog.LevelError)
	slog.SetDefault(slog.New(slogor.NewHandler(os.Stderr, slogor.SetTimeFormat(time.TimeOnly), slogor.ShowSource(), slogor.SetLevel(logLevelSetter))))
}

func NewLogger() *Log {
	l := &Log{
		Current: &LogItem{},
		mutex:   &sync.Mutex{},
	}
	level := slog.LevelError
	switch *logLevel {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		slog.Error("unknown log level", "level", *logLevel, "valid_levels", []string{"debug", "warn", "info", "error"})
		level = slog.LevelDebug
	}
	logLevelSetter.Set(level)
	l.Logger = slog.New(NewLogWriter(l))
	l.Writer = slog.New(slogor.NewHandler(&l.Scratch, slogor.SetLevel(slog.LevelDebug), slogor.SetTimeFormat(time.TimeOnly), slogor.ShowSource()))
	l.WriterNoColor = slog.New(slogor.NewHandler(&l.Scratch, slogor.SetLevel(slog.LevelDebug), slogor.SetTimeFormat(time.TimeOnly), slogor.ShowSource(), slogor.DisableColor()))
	return l
}

func (l *Log) Enter() {
	ni := &LogItem{}

	// Not using runtime.Stack() to avoid stopping the world
	var pc uintptr
	pc, _, _, _ = runtime.Caller(1)
	fs := runtime.CallersFrames([]uintptr{pc})
	f, _ := fs.Next()
	_, fn, _ := strings.Cut(f.Function, "cel/")

	l.mutex.Lock()
	ni.Function = make([]string, len(l.Current.Function)+1)
	copy(ni.Function, l.Current.Function)
	ni.Function[len(ni.Function)-1] = fn
	l.Current = ni
	l.mutex.Unlock()
}

// Leave saves our item if it had records, and saves a temporary
// function with one function popped for the next record to use
func (l *Log) Leave() {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	// Only add item if it had some number of records
	if len(l.Current.Records) > 0 {
		l.Items = append(l.Items, l.Current)
	}
	ni := &LogItem{}
	ni.Function = make([]string, len(l.Current.Function)-1)
	for i, s := range l.Current.Function[:len(l.Current.Function)-1] {
		ni.Function[i] = s
	}
	l.Current = ni
}

func (l *Log) Add(rec slog.Record) {
	l.mutex.Lock()
	l.Current.Records = append(l.Current.Records, rec)
	l.mutex.Unlock()
}

func (l *Log) DumpLogs() {
	for _, i := range l.Items {
		fmt.Println(strings.Join(i.Function, "/"))
		for _, r := range i.Records {
			l.Writer.Handler().Handle(context.Background(), r)
			fmt.Print(l.Scratch.String())
			l.Scratch.Reset()
		}
	}
}
