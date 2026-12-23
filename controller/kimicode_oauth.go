package controller

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

type kimiCodeAuthStartRequest struct {
	Region string `json:"region"`
}

func kimiCodeAuthSessionKey(channelID int, field string) string {
	return "kimicode_auth_" + field + "_" + strconv.Itoa(channelID)
}

func kimiCodeSessionInt64(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

func loadKimiCodeAuthChannel(c *gin.Context, channelID int) (*model.Channel, bool) {
	ch, err := model.GetChannelById(channelID, true)
	if err != nil || ch == nil {
		common.ApiErrorI18n(c, i18n.MsgChannelNotExists)
		return nil, false
	}
	if ch.Type != constant.ChannelTypeKimiCode {
		common.ApiErrorI18n(c, i18n.MsgChannelTypeNotMatched)
		return nil, false
	}
	if ch.ChannelInfo.IsMultiKey {
		common.ApiErrorI18n(c, i18n.MsgChannelMultiKeyUnsupported)
		return nil, false
	}
	return ch, true
}

func startKimiCodeAuth(c *gin.Context, channelID int) {
	request := kimiCodeAuthStartRequest{}
	if c.Request != nil && c.Request.Body != nil {
		if err := common.DecodeJson(c.Request.Body, &request); err != nil && !errors.Is(err, io.EOF) {
			common.ApiErrorI18n(c, i18n.MsgInvalidParams)
			return
		}
	}

	proxyURL := ""
	baseURL := ""
	deviceID := ""
	if channelID > 0 {
		ch, ok := loadKimiCodeAuthChannel(c, channelID)
		if !ok {
			return
		}
		proxyURL = ch.GetSetting().Proxy
		baseURL = ch.GetBaseURL()
		if existingKey, err := service.ParseKimiCodeOAuthKey(ch.Key); err == nil {
			deviceID = existingKey.DeviceID
		}
	}

	region := strings.ToLower(strings.TrimSpace(request.Region))
	if region == "" {
		if channelID > 0 {
			region = service.RegionFromKimiCodeBaseURL(baseURL, "")
		} else {
			region = "cn"
		}
	} else if region != "cn" && region != "global" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	flow, err := service.StartKimiCodeDeviceFlow(ctx, proxyURL, region, deviceID)
	if err != nil {
		common.SysError("failed to start kimi code device flow: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthStartFailed)
		return
	}

	session := sessions.Default(c)
	session.Set(kimiCodeAuthSessionKey(channelID, "device_code"), flow.DeviceCode)
	session.Set(kimiCodeAuthSessionKey(channelID, "user_code"), flow.UserCode)
	session.Set(kimiCodeAuthSessionKey(channelID, "region"), flow.Region)
	session.Set(kimiCodeAuthSessionKey(channelID, "device_id"), flow.DeviceID)
	session.Set(kimiCodeAuthSessionKey(channelID, "expires_at"), flow.ExpiresAt)
	session.Set(kimiCodeAuthSessionKey(channelID, "interval_ms"), flow.IntervalMs)
	if err := session.Save(); err != nil {
		common.SysError("failed to save kimi code auth session: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthStartFailed)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"region":                    flow.Region,
			"user_code":                 flow.UserCode,
			"verification_url":          flow.VerificationURL,
			"verification_url_complete": flow.VerificationURLComplete,
			"interval_ms":               flow.IntervalMs,
			"expires_in":                flow.ExpiresIn,
		},
	})
}

func pollKimiCodeAuth(c *gin.Context, channelID int) {
	session := sessions.Default(c)
	getString := func(field string) string {
		v, _ := session.Get(kimiCodeAuthSessionKey(channelID, field)).(string)
		return v
	}
	getInt64 := func(field string) int64 {
		return kimiCodeSessionInt64(session.Get(kimiCodeAuthSessionKey(channelID, field)))
	}

	deviceCode := getString("device_code")
	if deviceCode == "" {
		common.ApiErrorI18n(c, i18n.MsgOAuthFlowNotStarted)
		return
	}
	expiresAt := getInt64("expires_at")
	if expiresAt > 0 && time.Now().Unix() >= expiresAt {
		clearKimiCodeAuthSession(c, channelID)
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"status": "expired"}})
		return
	}

	region := strings.ToLower(strings.TrimSpace(getString("region")))
	if region == "" {
		region = "cn"
	}
	deviceID := getString("device_id")
	intervalMs := getInt64("interval_ms")
	userCode := getString("user_code")

	proxyURL := ""
	var ch *model.Channel
	if channelID > 0 {
		loaded, ok := loadKimiCodeAuthChannel(c, channelID)
		if !ok {
			return
		}
		ch = loaded
		proxyURL = ch.GetSetting().Proxy
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	result, err := service.PollKimiCodeDeviceFlow(ctx, proxyURL, region, deviceID, deviceCode, intervalMs)
	if err != nil {
		common.SysError("failed to poll kimi code device flow: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthPollRetry)
		return
	}

	switch result.Status {
	case "pending":
		interval := result.IntervalMs
		if interval <= 0 {
			interval = intervalMs
		}
		if interval <= 0 {
			interval = 5000
		}
		session.Set(kimiCodeAuthSessionKey(channelID, "interval_ms"), interval)
		if err := session.Save(); err != nil {
			common.SysError("failed to persist kimi code poll interval: " + err.Error())
			common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthPollRetry)
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"status": "pending", "interval_ms": interval}})
	case "denied", "expired":
		clearKimiCodeAuthSession(c, channelID)
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"status": result.Status}})
	case "ready":
		oauthKey := result.Key
		if oauthKey == nil {
			common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthPollRetry)
			return
		}
		oauthKey.Region = region
		if strings.TrimSpace(oauthKey.DeviceID) == "" {
			oauthKey.DeviceID = deviceID
		}
		oauthKey.Type = "kimi_code"
		oauthKey.AuthRequired = false
		encoded, err := oauthKey.Marshal()
		if err != nil {
			common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthSaveFailed)
			return
		}

		if channelID == 0 {
			clearKimiCodeAuthSession(c, channelID)
			c.JSON(http.StatusOK, gin.H{
				"success": true,
				"message": "generated",
				"data": gin.H{
					"status":     "ready",
					"region":     region,
					"user_code":  userCode,
					"expires_at": oauthKey.ExpiresAt,
					"base_url":   service.DefaultKimiCodeBaseURL(region),
					"key":        encoded,
				},
			})
			return
		}

		updated, err := model.UpdateSingleChannelKey(channelID, encoded)
		if err != nil {
			common.SysError("failed to save kimi code oauth credential: " + err.Error())
			common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthSaveFailed)
			return
		}
		if !updated {
			common.ApiErrorI18n(c, i18n.MsgChannelMultiKeyUnsupported)
			return
		}

		defaultRoot := service.DefaultKimiCodeBaseURL(region)
		rawBase := ""
		if ch.BaseURL != nil {
			rawBase = strings.TrimSpace(*ch.BaseURL)
		}
		effectiveBaseURL := ch.GetBaseURL()
		if isKimiCodeOfficialDefaultRoot(rawBase) {
			normalizedCurrent := service.NormalizeKimiCodeBaseURL(rawBase)
			if rawBase == "" {
				normalizedCurrent = constant.KimiCodeDefaultBaseURLCN
			}
			if !strings.EqualFold(normalizedCurrent, defaultRoot) || effectiveBaseURL != defaultRoot {
				if err := model.DB.Model(&model.Channel{}).Where("id = ?", channelID).Update("base_url", defaultRoot).Error; err != nil {
					common.SysError("failed to update kimi code default base_url: " + err.Error())
				} else {
					effectiveBaseURL = defaultRoot
				}
			} else {
				effectiveBaseURL = defaultRoot
			}
		}

		safeInitKimiCodeModelCache()
		clearKimiCodeAuthSession(c, channelID)
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "saved",
			"data": gin.H{
				"status":     "ready",
				"region":     region,
				"user_code":  userCode,
				"expires_at": oauthKey.ExpiresAt,
				"channel_id": channelID,
				"base_url":   effectiveBaseURL,
			},
		})
	default:
		common.ApiErrorI18n(c, i18n.MsgKimiCodeAuthPollRetry)
	}
}

func isKimiCodeOfficialDefaultRoot(raw string) bool {
	switch strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "/")) {
	case "",
		"https://api.kimi.com",
		"https://api.kimi.com/coding",
		"https://api.kimi.com/coding/v1",
		"https://api.kimi.ai",
		"https://api.kimi.ai/coding",
		"https://api.kimi.ai/coding/v1":
		return true
	default:
		return false
	}
}

func safeInitKimiCodeModelCache() {
	defer func() {
		if r := recover(); r != nil {
			common.SysError("kimi code InitChannelCache failed to complete")
		}
	}()
	model.InitChannelCache()
}

func clearKimiCodeAuthSession(c *gin.Context, channelID int) {
	session := sessions.Default(c)
	for _, field := range []string{"device_code", "user_code", "region", "device_id", "expires_at", "interval_ms"} {
		session.Delete(kimiCodeAuthSessionKey(channelID, field))
	}
	if err := session.Save(); err != nil {
		common.SysError("failed to clear kimi code auth session: " + err.Error())
	}
}

func StartKimiCodeAuth(c *gin.Context) { startKimiCodeAuth(c, 0) }

func StartKimiCodeAuthForChannel(c *gin.Context) {
	channelID, err := strconv.Atoi(c.Param("id"))
	if err != nil || channelID <= 0 {
		common.ApiErrorI18n(c, i18n.MsgChannelIdFormatError)
		return
	}
	startKimiCodeAuth(c, channelID)
}

func PollKimiCodeAuth(c *gin.Context) { pollKimiCodeAuth(c, 0) }

func PollKimiCodeAuthForChannel(c *gin.Context) {
	channelID, err := strconv.Atoi(c.Param("id"))
	if err != nil || channelID <= 0 {
		common.ApiErrorI18n(c, i18n.MsgChannelIdFormatError)
		return
	}
	pollKimiCodeAuth(c, channelID)
}

func RefreshKimiCodeChannelCredential(c *gin.Context) {
	channelID, err := strconv.Atoi(c.Param("id"))
	if err != nil || channelID <= 0 {
		common.ApiErrorI18n(c, i18n.MsgChannelIdFormatError)
		return
	}
	if _, ok := loadKimiCodeAuthChannel(c, channelID); !ok {
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	oauthKey, ch, err := service.RefreshKimiCodeChannelCredential(ctx, channelID, true)
	if err != nil {
		common.SysError("failed to refresh kimi code credential: " + err.Error())
		if errors.Is(err, service.ErrKimiCodeAuthRequired) {
			common.ApiErrorI18n(c, i18n.MsgKimiCodeReauthRequired)
		} else {
			common.ApiErrorI18n(c, i18n.MsgKimiCodeRefreshFailed)
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"channel_id":    ch.Id,
			"expires_at":    oauthKey.ExpiresAt,
			"last_refresh":  oauthKey.LastRefresh,
			"auth_required": false,
		},
	})
}
