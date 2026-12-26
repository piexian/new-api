package logger

import (
	"compress/gzip"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// 每个实例只串行压缩已轮转的文件，压缩期间不阻塞日志写入。
func (s *FileStore) maintain() {
	for {
		s.mu.Lock()
		if len(s.pending) == 0 {
			s.running = false
			s.mu.Unlock()
			break
		}
		info := s.pending[0]
		s.pending = s.pending[1:]
		s.mu.Unlock()

		if err := s.compress(info); err != nil {
			fmt.Fprintf(os.Stderr, "logger: compressing %s: %v\n", info.Name(), err)
		}
		logFileOps.Lock()
		delete(logFileOps.busy, filepath.Join(s.config.Dir, info.Name()))
		logFileOps.Unlock()
	}
	if s.config.MaxFiles > 0 || s.config.MaxDays > 0 {
		_, _, failed, err := s.cleanup(s.config.MaxFiles, s.config.MaxDays)
		if err != nil || len(failed) != 0 {
			fmt.Fprintf(os.Stderr, "logger: automatic cleanup: %v, failed files: %v\n", err, failed)
		}
	}
}

func (s *FileStore) compress(info fs.FileInfo) (err error) {
	root, err := s.openDir()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := checkLogFile(root, info); err != nil {
		return err
	}
	name := info.Name()
	src, err := root.Open(name)
	if err != nil {
		return err
	}
	defer src.Close()
	opened, err := src.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(opened, info) {
		return fmt.Errorf("log file replaced: %s", name)
	}

	tmp := "." + name + "." + rand.Text() + ".tmp"
	dst, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Remove(tmp)) }()
	writer := gzip.NewWriter(dst)
	writer.ModTime = info.ModTime()
	_, copyErr := io.Copy(writer, src)
	if err := errors.Join(copyErr, writer.Close(), dst.Sync(), dst.Close()); err != nil {
		return err
	}
	if err := root.Chtimes(tmp, info.ModTime(), info.ModTime()); err != nil {
		return err
	}

	// 硬链接让完整的归档一次可见，目标已存在时不会被覆盖。
	logFileOps.Lock()
	defer logFileOps.Unlock()
	if err := checkLogFile(root, info); err != nil {
		return err
	}
	if err := root.Link(tmp, name+".gz"); err != nil {
		return err
	}
	return root.Remove(name)
}

func checkLogFile(root *os.Root, info fs.FileInfo) error {
	current, err := root.Lstat(info.Name())
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(current, info) ||
		current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("log file changed: %s", info.Name())
	}
	return nil
}
