package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSecurityHardeningControllerDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "security.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.AuditEvent{}, &model.Log{}))

	prevDB, prevLogDB, prevAuditDB, prevRedis := model.DB, model.LOG_DB, model.AUDIT_DB, common.RedisEnabled
	model.DB, model.LOG_DB, model.AUDIT_DB, common.RedisEnabled = db, db, db, false
	t.Cleanup(func() {
		model.DB, model.LOG_DB, model.AUDIT_DB, common.RedisEnabled = prevDB, prevLogDB, prevAuditDB, prevRedis
		if sqlDB, closeErr := db.DB(); closeErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestAdminUserListingHidesHigherOrEqualRolesAndMasksSettingSecrets(t *testing.T) {
	db := setupSecurityHardeningControllerDB(t)

	secretSetting := `{"webhook_url":"https://hooks.example/secret","webhook_secret":"whsec_123","gotify_token":"gt_456","bark_url":"https://bark.example/key123","notify_type":"webhook"}`
	users := []model.User{
		{Id: 1, Username: "rootuser", AffCode: "aff1", Role: common.RoleRootUser, Status: common.UserStatusEnabled, Setting: secretSetting},
		{Id: 2, Username: "peeradmin", AffCode: "aff2", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, Setting: secretSetting},
		{Id: 3, Username: "alice", AffCode: "aff3", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Setting: secretSetting},
	}
	for i := range users {
		require.NoError(t, db.Create(&users[i]).Error)
	}

	router := gin.New()
	router.GET("/api/user/", func(c *gin.Context) {
		c.Set("id", 2)
		c.Set("role", common.RoleAdminUser)
		GetAllUsers(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/user/?p=1&page_size=20", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			Items []model.User `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.True(t, resp.Success)
	require.Len(t, resp.Data.Items, 1)
	require.Equal(t, "alice", resp.Data.Items[0].Username)
	require.NotContains(t, resp.Data.Items[0].Setting, "whsec_123")
	require.NotContains(t, resp.Data.Items[0].Setting, "gt_456")
	require.NotContains(t, resp.Data.Items[0].Setting, "bark.example")
	require.NotContains(t, resp.Data.Items[0].Setting, "hooks.example")
}

func TestAccessTokenGenerateRejectsAccessTokenAuthAndSupportsRevoke(t *testing.T) {
	db := setupSecurityHardeningControllerDB(t)
	user := model.User{
		Id:       5,
		Username: "bob",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
	}
	require.NoError(t, db.Create(&user).Error)

	// 1. AccessToken auth cannot rotate itself
	router := gin.New()
	router.POST("/api/user/token/via-token", func(c *gin.Context) {
		c.Set("id", 5)
		c.Set("username", "bob")
		c.Set("role", common.RoleCommonUser)
		c.Set("use_access_token", true)
		GenerateAccessToken(c)
	})
	router.POST("/api/user/token/via-session", func(c *gin.Context) {
		c.Set("id", 5)
		c.Set("username", "bob")
		c.Set("role", common.RoleCommonUser)
		GenerateAccessToken(c)
	})
	router.DELETE("/api/user/token", func(c *gin.Context) {
		c.Set("id", 5)
		c.Set("username", "bob")
		c.Set("role", common.RoleCommonUser)
		RevokeAccessToken(c)
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/user/token/via-token", nil))
	require.Equal(t, http.StatusForbidden, rec.Code)

	// 2. Browser session can generate token and writes audit event
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/user/token/via-session", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var genResp struct {
		Success bool   `json:"success"`
		Data    string `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &genResp))
	require.True(t, genResp.Success)
	require.NotEmpty(t, genResp.Data)

	// 3. Revoke clears access_token in DB and writes audit event
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/user/token", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var refreshed model.User
	require.NoError(t, db.First(&refreshed, 5).Error)
	require.Empty(t, refreshed.AccessToken)

	events, total, err := model.QueryAuditEvents(model.AuditEventQuery{
		Category: model.AuditCategoryCredential,
		UserId:   5,
	}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	actions := []string{events[0].Action, events[1].Action}
	require.ElementsMatch(t, []string{"access_token.generate", "access_token.revoke"}, actions)
}

func TestDeleteHistoryLogsRejectsFutureAndZeroTimestamp(t *testing.T) {
	setupSecurityHardeningControllerDB(t)

	router := gin.New()
	router.DELETE("/api/log/", func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("username", "root")
		c.Set("role", common.RoleRootUser)
		DeleteHistoryLogs(c)
	})

	futureTs := strconv.FormatInt(common.GetTimestamp()+3600, 10)
	for _, query := range []string{"?target_timestamp=0", "?target_timestamp=-10", "?target_timestamp=" + futureTs} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/log/"+query, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Success bool `json:"success"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.False(t, resp.Success, "query=%s should be rejected", query)
	}
}
