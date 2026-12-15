package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAuditEventsAPIReturnsLocalizedSummaryAndLabels(t *testing.T) {
	db := setupChannelStatusControllerTestDB(t)

	require.NoError(t, db.Create(&model.User{
		Id: 1, Username: "audit-root", Role: common.RoleRootUser, Group: "default", Status: common.UserStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&model.AuditEvent{
		Category: model.AuditCategoryCredential, Action: "token.key_view", Outcome: model.AuditOutcomeSuccess,
		ActorUserId: 1, ActorUsername: "audit-root", AuthMethod: "session", ResourceType: "token", ResourceId: "9",
		Summary: "Viewed the plaintext API key of token api (ID: 9)",
		Details: model.EncodeAuditDetails(map[string]interface{}{"token_id": 9, "token_name": "api"}),
	}).Error)

	for _, tt := range []struct {
		language, wantSummary, wantActionLabel string
	}{
		{"zh", "查看了令牌 api（ID：9）的明文密钥", "查看令牌密钥"},
		{"en", "Viewed the plaintext API key of token api (ID: 9)", "View token key"},
	} {
		t.Run(tt.language, func(t *testing.T) {
			setting, err := common.Marshal(dto.UserSetting{Language: tt.language})
			require.NoError(t, err)
			require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("setting", string(setting)).Error)

			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set("id", 1)
				c.Set("role", common.RoleRootUser)
				c.Next()
			})
			router.GET("/api/audit-events/", GetAuditEvents)
			router.GET("/api/audit-events/self", GetSelfAuditEvents)

			for _, path := range []string{"/api/audit-events/", "/api/audit-events/self"} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				require.Equal(t, http.StatusOK, w.Code, path)

				var result struct {
					Success bool `json:"success"`
					Data    struct {
						Items []model.AuditEvent `json:"items"`
					} `json:"data"`
				}
				require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result), path)
				require.True(t, result.Success, "%s: %s", path, w.Body.String())
				require.Len(t, result.Data.Items, 1, path)
				require.Equal(t, tt.wantSummary, result.Data.Items[0].Summary, path)
				require.Equal(t, tt.wantActionLabel, result.Data.Items[0].ActionLabel, path)
				require.Equal(t, "session", result.Data.Items[0].AuthMethod, "raw values must stay available for filtering")
			}
		})
	}
}
