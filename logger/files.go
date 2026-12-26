package logger

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

const logFileTime = "20060102150405"

type FileConfig struct {
	Dir                          string
	MaxSizeMB, MaxDays, MaxFiles int
	Compress                     bool
}

type FileInfo struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
	Legacy  bool      `json:"legacy"`
}

type logFile struct {
	file     *os.File
	created  time.Time
	sequence int
	size     int64
}

type FileStore struct {
	config FileConfig
	dir    fs.FileInfo

	mu       sync.Mutex
	main     logFile
	fallback logFile
	closed   bool
	pending  []fs.FileInfo
	running  bool
	workers  sync.WaitGroup
}

// 同一进程内切换日志配置时，新旧实例可能共用目录。
var logFileOps = struct {
	sync.Mutex
	busy map[string]bool
}{busy: make(map[string]bool)}

func NewFileStore(config FileConfig) (*FileStore, error) {
	if config.Dir == "" {
		return nil, errors.New("log directory not configured")
	}
	if config.MaxSizeMB < 0 || int64(config.MaxSizeMB) > math.MaxInt64>>20 ||
		config.MaxDays < 0 || config.MaxDays > math.MaxInt32 || config.MaxFiles < 0 {
		return nil, errors.New("invalid log rotation limits")
	}
	dir, err := filepath.Abs(config.Dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a log directory: %s", dir)
	}
	config.Dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	return &FileStore{config: config, dir: info}, nil
}

func (s *FileStore) openDir() (*os.Root, error) {
	root, err := os.OpenRoot(s.config.Dir)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err == nil && os.SameFile(info, s.dir) {
		return root, nil
	}
	root.Close()
	return nil, errors.Join(errors.New("log directory changed"), err)
}

func (s *FileStore) CurrentPath() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.main.file == nil {
		return ""
	}
	return s.main.file.Name()
}

func (s *FileStore) Write(p []byte, fallback bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return os.ErrClosed
	}
	if len(p) == 0 {
		return nil
	}

	active, prefix := &s.main, "newapi-"
	if fallback {
		active, prefix = &s.fallback, "newapi-fallback-"
	}
	now := time.Now()
	newDay := now.Year() != active.created.Year() || now.YearDay() != active.created.YearDay()
	limit := int64(s.config.MaxSizeMB) << 20
	full := limit > 0 && active.size > 0 && int64(len(p)) > limit-active.size
	if active.file == nil || newDay || full {
		if err := s.rotate(active, prefix, now); err != nil {
			if active.file == nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "logger: rotation failed, continuing with %s: %v\n", active.file.Name(), err)
		}
	}
	n, err := active.file.Write(p)
	active.size += int64(n)
	return err
}

// 先独占创建新文件，成功后再把旧文件交给归档任务。
func (s *FileStore) rotate(active *logFile, prefix string, now time.Time) error {
	root, err := s.openDir()
	if err != nil {
		return err
	}
	defer root.Close()
	logFileOps.Lock()
	defer logFileOps.Unlock()

	sequence := 0
	if active.created.Unix() == now.Unix() {
		sequence = active.sequence + 1
	}
	next, err := createLogFile(root, prefix, now, sequence)
	if err != nil {
		return err
	}
	logFileOps.busy[next.file.Name()] = true
	if old := active.file; old != nil {
		info, statErr := old.Stat()
		err := errors.Join(statErr, old.Close())
		if err != nil {
			fmt.Fprintf(os.Stderr, "logger: closing %s: %v\n", old.Name(), err)
		}
		if s.config.Compress && err == nil {
			s.pending = append(s.pending, info)
		} else {
			delete(logFileOps.busy, old.Name())
		}
	}
	*active = next
	if !s.running && (len(s.pending) > 0 || s.config.MaxDays > 0 || s.config.MaxFiles > 0) {
		s.running = true
		s.workers.Go(s.maintain)
	}
	return nil
}

func createLogFile(root *os.Root, prefix string, now time.Time, sequence int) (logFile, error) {
	stem := prefix + now.Format(logFileTime)
	for ; ; sequence++ {
		name := stem
		if sequence > 0 {
			name += "-" + strconv.Itoa(sequence)
		}
		name += ".log"
		if logFileOps.busy[filepath.Join(root.Name(), name)] {
			continue
		}
		if _, err := root.Lstat(name + ".gz"); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return logFile{}, err
		}
		file, err := root.OpenFile(name, os.O_APPEND|os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if !errors.Is(err, fs.ErrExist) {
			return logFile{file: file, created: now, sequence: sequence}, err
		}
	}
}

func (s *FileStore) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.workers.Wait()

	s.mu.Lock()
	defer s.mu.Unlock()
	logFileOps.Lock()
	defer logFileOps.Unlock()
	var err error
	for _, active := range []*logFile{&s.main, &s.fallback} {
		if active.file != nil {
			err = errors.Join(err, active.file.Close())
			delete(logFileOps.busy, active.file.Name())
			*active = logFile{}
		}
	}
	return err
}
