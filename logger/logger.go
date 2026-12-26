package logger

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

var WriterMu sync.RWMutex
var debugEnabled bool
var files *FileStore
var fileEnabled atomic.Bool

func Files() *FileStore { return files }

func SetFileEnabled(enabled bool) { fileEnabled.Store(enabled) }

func SetupLogger(dir string, debug bool) {
	debugEnabled = debug
	log.SetOutput(NewEventWriter(Info, "system"))
	fileEnabled.Store(true)
	if files != nil {
		_ = files.Close()
		files = nil
	}
	if dir == "" {
		return
	}
	var err error
	files, err = NewFileStore(loadFileConfig(dir))
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open runtime log directory:", err)
		return
	}
	gin.DefaultWriter = io.MultiWriter(os.Stdout, fileWriter{})
	gin.DefaultErrorWriter = io.MultiWriter(os.Stderr, fileWriter{})
}

type fileWriter struct{}

func (fileWriter) Write(p []byte) (int, error) {
	if !fileEnabled.Load() {
		return len(p), nil
	}
	if files == nil {
		return 0, os.ErrClosed
	}
	if err := files.Write(p, false); err != nil {
		return 0, err
	}
	return len(p), nil
}

func loadFileConfig(dir string) FileConfig {
	config := FileConfig{Dir: dir, MaxSizeMB: 100, MaxDays: 7, MaxFiles: 20, Compress: true}
	if value, ok := runtimeLogIntEnv("RUNTIME_LOG_MAX_SIZE_MB"); ok {
		config.MaxSizeMB = value
	}
	if value, ok := runtimeLogIntEnv("RUNTIME_LOG_MAX_DAYS"); ok {
		config.MaxDays = value
	}
	if value, ok := runtimeLogIntEnv("RUNTIME_LOG_MAX_FILES"); ok {
		config.MaxFiles = value
	}
	if value, ok := os.LookupEnv("RUNTIME_LOG_COMPRESS"); ok {
		config.Compress = !strings.EqualFold(strings.TrimSpace(value), "false")
	}
	return config
}

func runtimeLogIntEnv(name string) (int, bool) {
	value, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(value) == "" {
		return 0, false
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 0 {
		fmt.Fprintf(os.Stderr, "logger: invalid %s, using default\n", name)
		return 0, false
	}
	return parsed, true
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
	if summary, keep := aggregateEvent(e); summary != nil {
		writeEvent(prepare(nil, *summary))
		if !keep {
			return
		}
	} else if !keep {
		return
	}
	writeEvent(e)
}

func writeEvent(e Event) {
	WriterMu.RLock()
	writer := gin.DefaultErrorWriter
	if e.Level == Info {
		writer = gin.DefaultWriter
	}
	if _, err := writer.Write(e.line()); err != nil {
		fmt.Fprintln(os.Stderr, "runtime log write failed:", err)
	}
	WriterMu.RUnlock()
	enqueueEvent(e)
}
