package logger

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/gin-gonic/gin"
)

var WriterMu sync.RWMutex
var debugEnabled bool
var files *FileStore

func Files() *FileStore { return files }

func SetupLogger(dir string, debug bool) {
	debugEnabled = debug
	if dir == "" {
		return
	}
	var err error
	files, err = NewFileStore(FileConfig{Dir: dir})
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open runtime log directory:", err)
		return
	}
	gin.DefaultWriter = io.MultiWriter(os.Stdout, fileWriter{})
	gin.DefaultErrorWriter = io.MultiWriter(os.Stderr, fileWriter{})
}

type fileWriter struct{}

func (fileWriter) Write(p []byte) (int, error) {
	if err := files.Write(p, false); err != nil {
		return 0, err
	}
	return len(p), nil
}

func LogInfo(ctx context.Context, msg string)  { Log(ctx, Event{Level: Info, Message: msg}) }
func LogWarn(ctx context.Context, msg string)  { Log(ctx, Event{Level: Warn, Message: msg}) }
func LogError(ctx context.Context, msg string) { Log(ctx, Event{Level: Error, Message: msg}) }
func LogFatal(v ...any)                        { Log(nil, Event{Level: Fatal, Message: fmt.Sprint(v...)}); os.Exit(1) }
func LogDebug(ctx context.Context, msg string, args ...any) {
	if !debugEnabled {
		return
	}
	if len(args) > 0 {
		msg = fmt.Sprintf(msg, args...)
	}
	Log(ctx, Event{Level: Debug, Message: msg})
}

func Log(ctx context.Context, e Event) {
	if e.Level == Debug && !debugEnabled {
		return
	}
	e = prepare(ctx, e)
	WriterMu.RLock()
	writer := gin.DefaultErrorWriter
	if e.Level == Info {
		writer = gin.DefaultWriter
	}
	if _, err := writer.Write(e.line()); err != nil {
		fmt.Fprintln(os.Stderr, "runtime log write failed:", err)
	}
	WriterMu.RUnlock()
}
