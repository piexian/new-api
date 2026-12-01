package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

func buildMaskedTokenResponse(token *model.Token) *model.Token {
	if token == nil {
		return nil
	}
	maskedToken := *token
	maskedToken.Key = token.GetMaskedKey()
	return &maskedToken
}

func buildMaskedTokenResponses(tokens []*model.Token) []*model.Token {
	maskedTokens := make([]*model.Token, 0, len(tokens))
	for _, token := range tokens {
		maskedTokens = append(maskedTokens, buildMaskedTokenResponse(token))
	}
	return maskedTokens
}

func validateTokenInput(c *gin.Context, token *model.Token) bool {
	if len(token.Name) > 50 {
		common.ApiErrorI18n(c, i18n.MsgTokenNameTooLong)
		return false
	}
	if !token.UnlimitedQuota {
		if token.RemainQuota < 0 {
			common.ApiErrorI18n(c, i18n.MsgTokenQuotaNegative)
			return false
		}
		maxQuotaValue := int((1000000000 * common.QuotaPerUnit))
		if token.RemainQuota > maxQuotaValue {
			common.ApiErrorI18n(c, i18n.MsgTokenQuotaExceedMax, map[string]any{"Max": maxQuotaValue})
			return false
		}
	}
	if token.RateLimit < 0 || token.IpRateLimit < 0 {
		common.ApiErrorI18n(c, i18n.MsgTokenRateLimitNegative)
		return false
	}
	return true
}

func canEnableToken(c *gin.Context, token *model.Token) bool {
	if token.Status == common.TokenStatusExpired && token.ExpiredTime <= common.GetTimestamp() && token.ExpiredTime != -1 {
		common.ApiErrorI18n(c, i18n.MsgTokenExpiredCannotEnable)
		return false
	}
	if token.Status == common.TokenStatusExhausted && token.RemainQuota <= 0 && !token.UnlimitedQuota {
		common.ApiErrorI18n(c, i18n.MsgTokenExhaustedCannotEable)
		return false
	}
	return true
}

func getAdminTokenTargetUser(c *gin.Context) (*model.User, bool) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return nil, false
	}
	user, err := model.GetUserById(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionHigherLevel)
		return nil, false
	}
	return user, true
}

func readTokenIDParam(c *gin.Context) (int, bool) {
	tokenId, err := strconv.Atoi(c.Param("token_id"))
	if err != nil || tokenId <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return 0, false
	}
	return tokenId, true
}

func GetAllTokens(c *gin.Context) {
	userId := c.GetInt("id")
	pageInfo := common.GetPageQuery(c)
	tokens, err := model.GetAllUserTokens(userId, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	total, _ := model.CountUserTokens(userId)
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(buildMaskedTokenResponses(tokens))
	common.ApiSuccess(c, pageInfo)
}

func SearchTokens(c *gin.Context) {
	userId := c.GetInt("id")
	keyword := c.Query("keyword")
	token := c.Query("token")

	pageInfo := common.GetPageQuery(c)

	tokens, total, err := model.SearchUserTokens(userId, keyword, token, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(buildMaskedTokenResponses(tokens))
	common.ApiSuccess(c, pageInfo)
}

func GetToken(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	userId := c.GetInt("id")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token, err := model.GetTokenByIds(id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, buildMaskedTokenResponse(token))
}

func GetTokenKey(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	userId := c.GetInt("id")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token, err := model.GetTokenByIds(id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:     model.AuditCategoryCredential,
		Action:       "token.key_view",
		Outcome:      model.AuditOutcomeSuccess,
		TargetUserId: userId,
		ResourceType: "token",
		ResourceId:   strconv.Itoa(token.Id),
		Summary:      fmt.Sprintf("Viewed plaintext API key for token #%d (%s)", token.Id, token.Name),
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"token_id":   token.Id,
			"token_name": token.Name,
		}),
	})
	common.ApiSuccess(c, gin.H{
		"key": token.GetFullKey(),
	})
}

func GetTokenStatus(c *gin.Context) {
	tokenId := c.GetInt("token_id")
	userId := c.GetInt("id")
	token, err := model.GetTokenByIds(tokenId, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	expiredAt := token.ExpiredTime
	if expiredAt == -1 {
		expiredAt = 0
	}
	c.JSON(http.StatusOK, gin.H{
		"object":          "credit_summary",
		"total_granted":   token.RemainQuota,
		"total_used":      0, // not supported currently
		"total_available": token.RemainQuota,
		"expires_at":      expiredAt * 1000,
	})
}

func GetTokenUsage(c *gin.Context) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": i18n.T(c, i18n.MsgTokenNoAuthHeader),
		})
		return
	}

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": i18n.T(c, i18n.MsgTokenInvalidBearer),
		})
		return
	}
	tokenKey := parts[1]

	token, err := model.GetTokenByKey(strings.TrimPrefix(tokenKey, "sk-"), false)
	if err != nil {
		common.SysError("failed to get token by key: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgTokenGetInfoFailed)
		return
	}

	expiredAt := token.ExpiredTime
	if expiredAt == -1 {
		expiredAt = 0
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    true,
		"message": "ok",
		"data": gin.H{
			"object":               "token_usage",
			"name":                 token.Name,
			"total_granted":        token.RemainQuota + token.UsedQuota,
			"total_used":           token.UsedQuota,
			"total_available":      token.RemainQuota,
			"unlimited_quota":      token.UnlimitedQuota,
			"model_limits":         token.GetModelLimitsMap(),
			"model_limits_enabled": token.ModelLimitsEnabled,
			"expires_at":           expiredAt,
		},
	})
}

func AddToken(c *gin.Context) {
	token := model.Token{}
	if err := common.DecodeJson(c.Request.Body, &token); err != nil {
		common.ApiError(c, err)
		return
	}
	if !validateTokenInput(c, &token) {
		return
	}
	// 检查用户令牌数量是否已达上限
	maxTokens := operation_setting.GetMaxUserTokens()
	count, err := model.CountUserTokens(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if int(count) >= maxTokens {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": fmt.Sprintf("已达到最大令牌数量限制 (%d)", maxTokens),
		})
		return
	}
	key, err := common.GenerateKey()
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgTokenGenerateFailed)
		common.SysLog("failed to generate token key: " + err.Error())
		return
	}
	cleanToken := model.Token{
		UserId:             c.GetInt("id"),
		Name:               token.Name,
		Key:                key,
		CreatedTime:        common.GetTimestamp(),
		AccessedTime:       common.GetTimestamp(),
		ExpiredTime:        token.ExpiredTime,
		RemainQuota:        token.RemainQuota,
		UnlimitedQuota:     token.UnlimitedQuota,
		ModelLimitsEnabled: token.ModelLimitsEnabled,
		ModelLimits:        token.ModelLimits,
		AllowIps:           token.AllowIps,
		Group:              token.Group,
		CrossGroupRetry:    token.CrossGroupRetry,
		RateLimit:          token.RateLimit,
		IpRateLimit:        token.IpRateLimit,
	}
	err = cleanToken.Insert()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordUserSecurityAudit(c, cleanToken.UserId, "token.create", map[string]interface{}{
		"token_id":             cleanToken.Id,
		"token_name":           cleanToken.Name,
		"group":                cleanToken.Group,
		"unlimited_quota":      cleanToken.UnlimitedQuota,
		"remain_quota":         cleanToken.RemainQuota,
		"model_limits_enabled": cleanToken.ModelLimitsEnabled,
		"allow_ips_set":        cleanToken.AllowIps != nil && strings.TrimSpace(*cleanToken.AllowIps) != "",
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func DeleteToken(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	userId := c.GetInt("id")
	err := model.DeleteTokenById(id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordUserSecurityAudit(c, userId, "token.delete", map[string]interface{}{
		"token_id": id,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func UpdateToken(c *gin.Context) {
	userId := c.GetInt("id")
	statusOnly := c.Query("status_only")
	token := model.Token{}
	if err := common.DecodeJson(c.Request.Body, &token); err != nil {
		common.ApiError(c, err)
		return
	}
	if !validateTokenInput(c, &token) {
		return
	}
	cleanToken, err := model.GetTokenByIds(token.Id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if token.Status == common.TokenStatusEnabled && !canEnableToken(c, cleanToken) {
		return
	}
	if statusOnly != "" {
		cleanToken.Status = token.Status
	} else {
		// If you add more fields, please also update token.Update()
		cleanToken.Name = token.Name
		cleanToken.ExpiredTime = token.ExpiredTime
		cleanToken.RemainQuota = token.RemainQuota
		cleanToken.UnlimitedQuota = token.UnlimitedQuota
		cleanToken.ModelLimitsEnabled = token.ModelLimitsEnabled
		cleanToken.ModelLimits = token.ModelLimits
		cleanToken.AllowIps = token.AllowIps
		cleanToken.Group = token.Group
		cleanToken.CrossGroupRetry = token.CrossGroupRetry
		cleanToken.RateLimit = token.RateLimit
		cleanToken.IpRateLimit = token.IpRateLimit
	}
	err = cleanToken.Update()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordUserSecurityAudit(c, userId, "token.update", map[string]interface{}{
		"token_id":             cleanToken.Id,
		"token_name":           cleanToken.Name,
		"status_only":          statusOnly != "",
		"status":               cleanToken.Status,
		"group":                cleanToken.Group,
		"unlimited_quota":      cleanToken.UnlimitedQuota,
		"remain_quota":         cleanToken.RemainQuota,
		"model_limits_enabled": cleanToken.ModelLimitsEnabled,
		"allow_ips_set":        cleanToken.AllowIps != nil && strings.TrimSpace(*cleanToken.AllowIps) != "",
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildMaskedTokenResponse(cleanToken),
	})
}

func AdminGetUserTokens(c *gin.Context) {
	user, ok := getAdminTokenTargetUser(c)
	if !ok {
		return
	}
	pageInfo := common.GetPageQuery(c)
	tokens, err := model.GetAllUserTokens(user.Id, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	total, _ := model.CountUserTokens(user.Id)
	recordAuditEvent(c, model.AuditEvent{
		Category:       model.AuditCategoryDataAccess,
		Action:         "data_access.user_tokens_view",
		Outcome:        model.AuditOutcomeSuccess,
		TargetUserId:   user.Id,
		TargetUsername: user.Username,
		ResourceType:   "token",
		Summary:        fmt.Sprintf("Viewed token list for user %s (#%d)", user.Username, user.Id),
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"returned_count": len(tokens),
			"total":          total,
		}),
	})
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(buildMaskedTokenResponses(tokens))
	common.ApiSuccess(c, pageInfo)
}

func AdminGetUserToken(c *gin.Context) {
	user, ok := getAdminTokenTargetUser(c)
	if !ok {
		return
	}
	tokenId, ok := readTokenIDParam(c)
	if !ok {
		return
	}
	token, err := model.GetTokenByIds(tokenId, user.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:       model.AuditCategoryDataAccess,
		Action:         "data_access.user_token_view",
		Outcome:        model.AuditOutcomeSuccess,
		TargetUserId:   user.Id,
		TargetUsername: user.Username,
		ResourceType:   "token",
		ResourceId:     strconv.Itoa(token.Id),
		Summary:        fmt.Sprintf("Viewed token #%d (%s) for user %s (#%d)", token.Id, token.Name, user.Username, user.Id),
	})
	common.ApiSuccess(c, buildMaskedTokenResponse(token))
}

func AdminAddUserToken(c *gin.Context) {
	user, ok := getAdminTokenTargetUser(c)
	if !ok {
		return
	}
	token := model.Token{}
	if err := common.DecodeJson(c.Request.Body, &token); err != nil {
		common.ApiError(c, err)
		return
	}
	if !validateTokenInput(c, &token) {
		return
	}
	maxTokens := operation_setting.GetMaxUserTokens()
	count, err := model.CountUserTokens(user.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if int(count) >= maxTokens {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": fmt.Sprintf("已达到最大令牌数量限制 (%d)", maxTokens),
		})
		return
	}
	key, err := common.GenerateKey()
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgTokenGenerateFailed)
		common.SysLog("failed to generate token key: " + err.Error())
		return
	}
	cleanToken := model.Token{
		UserId:             user.Id,
		Name:               token.Name,
		Key:                key,
		Status:             common.TokenStatusEnabled,
		CreatedTime:        common.GetTimestamp(),
		AccessedTime:       common.GetTimestamp(),
		ExpiredTime:        token.ExpiredTime,
		RemainQuota:        token.RemainQuota,
		UnlimitedQuota:     token.UnlimitedQuota,
		ModelLimitsEnabled: token.ModelLimitsEnabled,
		ModelLimits:        token.ModelLimits,
		AllowIps:           token.AllowIps,
		Group:              token.Group,
		CrossGroupRetry:    token.CrossGroupRetry,
	}
	if err := cleanToken.Insert(); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, user.Id, "user.token_create", map[string]interface{}{
		"username":             user.Username,
		"token_id":             cleanToken.Id,
		"token_name":           cleanToken.Name,
		"group":                cleanToken.Group,
		"unlimited_quota":      cleanToken.UnlimitedQuota,
		"remain_quota":         cleanToken.RemainQuota,
		"model_limits_enabled": cleanToken.ModelLimitsEnabled,
	})
	common.ApiSuccess(c, buildMaskedTokenResponse(&cleanToken))
}

func AdminUpdateUserToken(c *gin.Context) {
	user, ok := getAdminTokenTargetUser(c)
	if !ok {
		return
	}
	tokenId, ok := readTokenIDParam(c)
	if !ok {
		return
	}
	statusOnly := c.Query("status_only")
	token := model.Token{}
	if err := common.DecodeJson(c.Request.Body, &token); err != nil {
		common.ApiError(c, err)
		return
	}
	if token.Id != 0 && token.Id != tokenId {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	token.Id = tokenId
	if !validateTokenInput(c, &token) {
		return
	}
	cleanToken, err := model.GetTokenByIds(token.Id, user.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if token.Status == common.TokenStatusEnabled && !canEnableToken(c, cleanToken) {
		return
	}
	if statusOnly != "" {
		cleanToken.Status = token.Status
	} else {
		cleanToken.Name = token.Name
		cleanToken.ExpiredTime = token.ExpiredTime
		cleanToken.RemainQuota = token.RemainQuota
		cleanToken.UnlimitedQuota = token.UnlimitedQuota
		cleanToken.ModelLimitsEnabled = token.ModelLimitsEnabled
		cleanToken.ModelLimits = token.ModelLimits
		cleanToken.AllowIps = token.AllowIps
		cleanToken.Group = token.Group
		cleanToken.CrossGroupRetry = token.CrossGroupRetry
		cleanToken.RateLimit = token.RateLimit
		cleanToken.IpRateLimit = token.IpRateLimit
	}
	if err := cleanToken.Update(); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, user.Id, "user.token_update", map[string]interface{}{
		"username":             user.Username,
		"token_id":             cleanToken.Id,
		"token_name":           cleanToken.Name,
		"status_only":          statusOnly != "",
		"status":               cleanToken.Status,
		"group":                cleanToken.Group,
		"unlimited_quota":      cleanToken.UnlimitedQuota,
		"remain_quota":         cleanToken.RemainQuota,
		"model_limits_enabled": cleanToken.ModelLimitsEnabled,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildMaskedTokenResponse(cleanToken),
	})
}

func AdminDeleteUserToken(c *gin.Context) {
	user, ok := getAdminTokenTargetUser(c)
	if !ok {
		return
	}
	tokenId, ok := readTokenIDParam(c)
	if !ok {
		return
	}
	if err := model.DeleteTokenById(tokenId, user.Id); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, user.Id, "user.token_delete", map[string]interface{}{
		"username": user.Username,
		"token_id": tokenId,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

type TokenBatch struct {
	Ids []int `json:"ids"`
}

func DeleteTokenBatch(c *gin.Context) {
	tokenBatch := TokenBatch{}
	if err := c.ShouldBindJSON(&tokenBatch); err != nil || len(tokenBatch.Ids) == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	userId := c.GetInt("id")
	count, err := model.BatchDeleteTokens(tokenBatch.Ids, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordUserSecurityAudit(c, userId, "token.batch_delete", map[string]interface{}{
		"token_ids":     tokenBatch.Ids,
		"deleted_count": count,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    count,
	})
}

func GetTokenKeysBatch(c *gin.Context) {
	tokenBatch := TokenBatch{}
	if err := c.ShouldBindJSON(&tokenBatch); err != nil || len(tokenBatch.Ids) == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if len(tokenBatch.Ids) > 100 {
		common.ApiErrorI18n(c, i18n.MsgBatchTooMany, map[string]any{"Max": 100})
		return
	}
	userId := c.GetInt("id")
	tokens, err := model.GetTokenKeysByIds(tokenBatch.Ids, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	keysMap := make(map[int]string)
	returnedIds := make([]int, 0, len(tokens))
	for _, t := range tokens {
		keysMap[t.Id] = t.GetFullKey()
		returnedIds = append(returnedIds, t.Id)
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:     model.AuditCategoryCredential,
		Action:       "token.batch_key_view",
		Outcome:      model.AuditOutcomeSuccess,
		TargetUserId: userId,
		ResourceType: "token",
		Summary:      fmt.Sprintf("Batch viewed %d plaintext API key(s)", len(returnedIds)),
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"requested_ids":  tokenBatch.Ids,
			"returned_ids":   returnedIds,
			"returned_count": len(returnedIds),
		}),
	})
	common.ApiSuccess(c, gin.H{"keys": keysMap})
}
