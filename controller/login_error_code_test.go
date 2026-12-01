package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestLoginBlockingErrorCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("apiDisabledUser includes code and structured disable fields", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/user/login", nil)

		apiDisabledUser(c, &model.User{
			Id:            42,
			Username:      "alice",
			DisableReason: "shared session abuse",
			DisabledUntil: 1800000000,
		})

		var body struct {
			Success bool   `json:"success"`
			Code    string `json:"code"`
			Message string `json:"message"`
			Data    struct {
				ErrorType     string `json:"error_type"`
				DisableReason string `json:"disable_reason"`
				DisabledUntil int64  `json:"disabled_until"`
				UserId        int    `json:"user_id"`
				Username      string `json:"username"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		require.False(t, body.Success)
		require.Equal(t, "user_disabled", body.Code)
		require.Equal(t, "user_disabled", body.Data.ErrorType)
		require.Equal(t, "shared session abuse", body.Data.DisableReason)
		require.EqualValues(t, 1800000000, body.Data.DisabledUntil)
		require.Equal(t, 42, body.Data.UserId)
		require.Equal(t, "alice", body.Data.Username)
	})

	t.Run("password login disabled emits password_login_disabled code", func(t *testing.T) {
		orig := common.PasswordLoginEnabled
		common.PasswordLoginEnabled = false
		t.Cleanup(func() { common.PasswordLoginEnabled = orig })

		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(`{"username":"a","password":"b"}`))
		c.Request.Header.Set("User-Agent", "Mozilla/5.0")

		Login(c)

		var body struct {
			Success bool   `json:"success"`
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		require.False(t, body.Success)
		require.Equal(t, "password_login_disabled", body.Code)
		require.NotEmpty(t, body.Message)
	})

	t.Run("missing user agent emits browser_env_invalid code", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(`{"username":"a","password":"b"}`))

		Login(c)

		var body struct {
			Success bool   `json:"success"`
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		require.False(t, body.Success)
		require.Equal(t, "browser_env_invalid", body.Code)
		require.NotEmpty(t, body.Message)
	})

	t.Run("oauth email repair emits oauth_email_repair_required code", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/user/login", nil)

		blocked := rejectOAuthEmailRepair(c, &model.User{Id: 7, Username: "ghuser", GitHubId: "12345"})
		require.True(t, blocked)

		var body struct {
			Success bool   `json:"success"`
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		require.False(t, body.Success)
		require.Equal(t, "oauth_email_repair_required", body.Code)
		require.NotEmpty(t, body.Message)
	})
}
