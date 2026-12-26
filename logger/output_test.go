package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLegacyLogsAreReadOnly(t *testing.T) {
	dir := t.TempDir()
	out, errOut := gin.DefaultWriter, gin.DefaultErrorWriter
	t.Cleanup(func() { gin.DefaultWriter, gin.DefaultErrorWriter = out, errOut; files = nil })
	for _, name := range []string{"oneapi-20250101.log", "oneapi-20260318000000.log", "newapi-20250102150000.log", "unrelated.log"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	SetupLogger(dir, false)
	if Files() == nil {
		t.Fatal("file sink missing")
	}
	defer Files().Close()
	LogInfo(nil, "first message")
	path := Files().CurrentPath()
	if !strings.HasPrefix(filepath.Base(path), "newapi-") {
		t.Fatal(path)
	}
	n, _, _, err := Files().Cleanup("by_count", 1)
	if err != nil || n != 1 {
		t.Fatalf("deleted %d: %v", n, err)
	}
	rows, err := Files().List()
	if err != nil || len(rows) != 3 || rows[0].Legacy || !rows[1].Legacy || !rows[2].Legacy {
		t.Fatalf("%+v: %v", rows, err)
	}
	LogError(nil, "second message")
	p, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(p), "first message") || !strings.Contains(string(p), "second message") {
		t.Fatal("active log was not preserved")
	}
	for _, name := range []string{"oneapi-20250101.log", "oneapi-20260318000000.log", "unrelated.log"} {
		p, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(p) != "old" {
			t.Fatal(name)
		}
	}
}
