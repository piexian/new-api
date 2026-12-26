package logger

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
)

const maxLogCount = 1000000

var logCount int
var setupLogLock sync.Mutex
var setupLogWorking bool
var currentLogPath string
var currentLogPathMu sync.RWMutex
var currentLogFile *os.File

func GetCurrentLogPath() string {
	currentLogPathMu.RLock()
	defer currentLogPathMu.RUnlock()
	return currentLogPath
}

var WriterMu sync.RWMutex
var debugEnabled bool

func SetupLogger(dir string, debug bool) {
	debugEnabled = debug
	directory = dir
	setupFile(dir)
}

var directory string

func setupFile(dir string) {
	defer func() {
		setupLogWorking = false
	}()
	if dir != "" {
		ok := setupLogLock.TryLock()
		if !ok {
			log.Println("setup log is already working")
			return
		}
		defer func() {
			setupLogLock.Unlock()
		}()
		logPath := filepath.Join(dir, fmt.Sprintf("oneapi-%s.log", time.Now().Format("20060102150405")))
		fd, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			log.Fatal("failed to open log file")
		}
		currentLogPathMu.Lock()
		oldFile := currentLogFile
		currentLogPath = logPath
		currentLogFile = fd
		currentLogPathMu.Unlock()

		WriterMu.Lock()
		gin.DefaultWriter = io.MultiWriter(os.Stdout, fd)
		gin.DefaultErrorWriter = io.MultiWriter(os.Stderr, fd)
		if oldFile != nil {
			_ = oldFile.Close()
		}
		WriterMu.Unlock()
	}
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
	logCount++
	if logCount > maxLogCount && !setupLogWorking {
		logCount = 0
		setupLogWorking = true
		gopool.Go(func() {
			setupFile(directory)
		})
	}
}
