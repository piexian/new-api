package logger

import (
	"cmp"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var logFilePattern = regexp.MustCompile(`^(?:newapi-(?:fallback-)?([0-9]{14})(?:-([1-9][0-9]*))?\.log(?:\.gz)?|oneapi-([0-9]{8}(?:[0-9]{6})?)\.log)$`)

type storedLog struct {
	fs.FileInfo
	legacy   bool
	stamp    string
	sequence string
}

func scanLogs(root *os.Root) ([]storedLog, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var files []storedLog
	for _, entry := range entries {
		match := logFilePattern.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() {
			continue
		}
		stamp := match[1] + match[3]
		if len(stamp) == 8 {
			stamp += "000000"
		}
		if _, err := time.Parse(logFileTime, stamp); err != nil {
			continue
		}
		info, err := root.Lstat(entry.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			files = append(files, storedLog{info, match[3] != "", stamp, match[2]})
		}
	}
	// 时间戳补齐到秒，数字序号先比长度再比字典序。
	slices.SortFunc(files, func(a, b storedLog) int {
		return cmp.Or(strings.Compare(b.stamp, a.stamp),
			cmp.Compare(len(b.sequence), len(a.sequence)), strings.Compare(b.sequence, a.sequence),
			strings.Compare(b.Name(), a.Name()))
	})
	return files, nil
}

func (s *FileStore) List() ([]FileInfo, error) {
	root, err := s.openDir()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	logFileOps.Lock()
	files, err := scanLogs(root)
	logFileOps.Unlock()
	if err != nil {
		return nil, err
	}
	result := make([]FileInfo, len(files))
	for i, f := range files {
		result[i] = FileInfo{Name: f.Name(), Size: f.Size(), ModTime: f.ModTime(), Legacy: f.legacy}
	}
	return result, nil
}

func (s *FileStore) Cleanup(mode string, value int) (deleted int, freed int64, failed []string, err error) {
	if value < 1 {
		return 0, 0, nil, errors.New("log retention value must be positive")
	}
	switch mode {
	case "by_count":
		return s.cleanup(value, 0)
	case "by_days":
		if value > math.MaxInt32 {
			return 0, 0, nil, errors.New("log retention days out of range")
		}
		return s.cleanup(0, value)
	default:
		return 0, 0, nil, errors.New("invalid log cleanup mode")
	}
}

func (s *FileStore) cleanup(maxFiles, maxDays int) (deleted int, freed int64, failed []string, err error) {
	root, err := s.openDir()
	if err != nil {
		return 0, 0, nil, err
	}
	defer root.Close()
	logFileOps.Lock()
	defer logFileOps.Unlock()
	files, err := scanLogs(root)
	if err != nil {
		return 0, 0, nil, err
	}
	cutoff := time.Now().AddDate(0, 0, -maxDays)
	count := 0
	for _, f := range files {
		if f.legacy {
			continue
		}
		count++
		expired := maxDays > 0 && f.ModTime().Before(cutoff)
		if !expired && (maxFiles == 0 || count <= maxFiles) {
			continue
		}
		if logFileOps.busy[filepath.Join(s.config.Dir, strings.TrimSuffix(f.Name(), ".gz"))] {
			continue
		}
		if checkLogFile(root, f.FileInfo) != nil || root.Remove(f.Name()) != nil {
			failed = append(failed, f.Name())
			continue
		}
		deleted++
		freed += f.Size()
	}
	return deleted, freed, failed, nil
}
