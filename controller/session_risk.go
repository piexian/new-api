package controller

import (
	"errors"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/risk_setting"
	"github.com/gin-gonic/gin"
)

func parseQueryBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// GetSessionRiskConfig 返回会话风控配置（含会话标识采集开关）。
func GetSessionRiskConfig(c *gin.Context) {
	common.ApiSuccess(c, risk_setting.GetRiskCenterSetting())
}

// UpdateSessionRiskConfig 更新会话标识采集开关，其余风控中心字段保持原值。
func UpdateSessionRiskConfig(c *gin.Context) {
	var req struct {
		SessionRecordingEnabled *bool `json:"session_recording_enabled"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.SessionRecordingEnabled == nil {
		common.ApiError(c, errors.New("session_recording_enabled is required"))
		return
	}
	merged := risk_setting.GetRiskCenterSetting()
	merged.SessionRecordingEnabled = *req.SessionRecordingEnabled
	riskConfigUpdateMu.Lock()
	defer riskConfigUpdateMu.Unlock()
	if err := saveRiskConfig("risk_center_setting.", &merged); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, risk_setting.GetRiskCenterSetting())
}

// ListSharedSessions 分页列出被多个用户共用的会话标识/缓存关联标识。
func ListSharedSessions(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	start, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	result, err := service.ListSharedSessions(service.SessionRiskListQuery{
		Kind:            c.DefaultQuery("kind", service.SessionRiskKindAll),
		Page:            pageInfo.GetPage(),
		PageSize:        pageInfo.GetPageSize(),
		Keyword:         c.Query("keyword"),
		Start:           start,
		End:             end,
		SortKey:         c.Query("sort"),
		SortOrder:       c.Query("order"),
		IncludeDisabled: parseQueryBool(c.Query("include_disabled")),
		IncludePassed:   parseQueryBool(c.Query("include_passed")),
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// BanSharedSessionUsers 批量封禁共用标识关联用户，封禁前校验放行保护并在请求携带的时间窗内复核关联关系。
func BanSharedSessionUsers(c *gin.Context) {
	var req service.SessionRiskBanRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := service.BanSharedSessionUsers(req, c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// ListSessionRiskPasses 分页查询已放行的共用会话/缓存风控键位。
func ListSessionRiskPasses(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	result, err := service.ListSessionRiskPasses(pageInfo.GetPage(), pageInfo.GetPageSize(), c.Query("keyword"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// PassSharedSession 放行指定共用风控键位（支持待审条目一键放行或手动预放行）。
func PassSharedSession(c *gin.Context) {
	var req service.SessionRiskPassRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := service.PassSharedSession(req, c.GetInt("id"), c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	markAuditLogged(c)
	common.ApiSuccess(c, result)
}

// DeleteSessionRiskPass 撤销指定风控键位的放行记录。
func DeleteSessionRiskPass(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if err := service.DeleteSessionRiskPass(id, c.GetInt("id"), c.ClientIP(), c.Request.UserAgent()); err != nil {
		common.ApiError(c, err)
		return
	}
	markAuditLogged(c)
	common.ApiSuccess(c, nil)
}
