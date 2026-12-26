package logger

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestEventSnapshot(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/v1/models?key=private-value", nil)
	c.Set("id", 7)
	c.Set("token_id", 8)
	c.Set(RequestIDKey, "req-a")
	for _, msg := range []string{`{"access_token":"private-value"}`, `{"refreshToken":"private-value"}`, `Authorization: Bearer private-value`, `Cookie: sid=private-value`, `body="private-value"`, `postgres://user:private-value@localhost/db`, `password: "private-value"`, `http://host/?param=private-value`} {
		e := prepare(c, Event{Message: "test\n" + msg})
		if e.RequestID != "req-a" || e.UserID != 7 || e.TokenID != 8 || e.Path != "/v1/models" {
			t.Fatal("incorrect request snapshot")
		}
		if strings.Contains(e.Message, "private-value") || strings.Count(string(e.line()), "\n") != 1 {
			t.Errorf("unsafe event: %q", e.Message)
		}
	}
}
