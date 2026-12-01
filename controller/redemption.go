package controller

import (
	"errors"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

func GetAllRedemptions(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	redemptions, total, err := model.GetAllRedemptions(pageInfo.GetStartIdx(), pageInfo.GetPageSize(), c.Query("type"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:     model.AuditCategoryDataAccess,
		Action:       "data_access.redemptions_view",
		Outcome:      model.AuditOutcomeSuccess,
		ResourceType: "redemption",
		Summary:      "Viewed redemption code list",
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"type":           c.Query("type"),
			"returned_count": len(redemptions),
		}),
	})
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(redemptions)
	common.ApiSuccess(c, pageInfo)
	return
}

func SearchRedemptions(c *gin.Context) {
	keyword := c.Query("keyword")
	pageInfo := common.GetPageQuery(c)
	redemptions, total, err := model.SearchRedemptions(keyword, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), c.Query("type"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:     model.AuditCategoryDataAccess,
		Action:       "data_access.redemptions_view",
		Outcome:      model.AuditOutcomeSuccess,
		ResourceType: "redemption",
		Summary:      "Searched redemption codes",
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"type":           c.Query("type"),
			"returned_count": len(redemptions),
		}),
	})
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(redemptions)
	common.ApiSuccess(c, pageInfo)
	return
}

func GetRedemption(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	redemption, err := model.GetRedemptionById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:     model.AuditCategoryDataAccess,
		Action:       "data_access.redemption_view",
		Outcome:      model.AuditOutcomeSuccess,
		ResourceType: "redemption",
		ResourceId:   strconv.Itoa(id),
		Summary:      "Viewed redemption code detail",
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"redemption_id": id,
			"name":          redemption.Name,
		}),
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    redemption,
	})
	return
}

func AddRedemption(c *gin.Context) {
	redemption, maxRedemptionsProvided, err := bindRedemptionPayload(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	redemption.Type = model.NormalizeRedemptionType(redemption.Type)
	if redemption.Type != model.RedemptionTypeRegistration && !operation_setting.IsPaymentComplianceConfirmed() {
		common.ApiErrorI18n(c, i18n.MsgPaymentComplianceRequired)
		return
	}
	if !maxRedemptionsProvided {
		redemption.MaxRedemptions = 1
	}
	if utf8.RuneCountInString(redemption.Name) == 0 || utf8.RuneCountInString(redemption.Name) > 20 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionNameLength)
		return
	}
	if !validateRedemptionTypePayload(c, &redemption) {
		return
	}
	if !validateRedemptionMaxRedemptions(c, redemption.MaxRedemptions) {
		return
	}
	if !validateRegistrationRedemptionLimit(c, redemption.Type, redemption.MaxRedemptions) {
		return
	}
	if redemption.Count <= 0 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionCountPositive)
		return
	}
	if redemption.Count > 100 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionCountMax)
		return
	}
	if valid, msg := validateExpiredTime(c, redemption.ExpiredTime); !valid {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": msg})
		return
	}
	var keys []string
	for i := 0; i < redemption.Count; i++ {
		key := common.GetUUID()
		cleanRedemption := model.Redemption{
			UserId:             c.GetInt("id"),
			Name:               redemption.Name,
			Key:                key,
			Type:               redemption.Type,
			CreatedTime:        common.GetTimestamp(),
			Quota:              redemption.Quota,
			SubscriptionPlanId: redemption.SubscriptionPlanId,
			ExpiredTime:        redemption.ExpiredTime,
			MaxRedemptions:     redemption.MaxRedemptions,
			RedeemedCount:      0,
		}
		err = cleanRedemption.Insert()
		if err != nil {
			common.SysError("failed to insert redemption: " + err.Error())
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": i18n.T(c, i18n.MsgRedemptionCreateFailed),
				"data":    keys,
			})
			return
		}
		keys = append(keys, key)
	}
	recordManageAudit(c, "redemption.create", map[string]interface{}{
		"name":            redemption.Name,
		"type":            redemption.Type,
		"count":           redemption.Count,
		"max_redemptions": redemption.MaxRedemptions,
		"quota":           logger.LogQuota(redemption.Quota),
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    keys,
	})
	return
}

func DeleteRedemption(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	err := model.DeleteRedemptionById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func UpdateRedemption(c *gin.Context) {
	statusOnly := c.Query("status_only")
	redemption, maxRedemptionsProvided, err := bindRedemptionPayload(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cleanRedemption, err := model.GetRedemptionById(redemption.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if statusOnly == "" {
		if utf8.RuneCountInString(redemption.Name) == 0 || utf8.RuneCountInString(redemption.Name) > 20 {
			common.ApiErrorI18n(c, i18n.MsgRedemptionNameLength)
			return
		}
		if !validateRedemptionTypePayload(c, &redemption) {
			return
		}
		if valid, msg := validateExpiredTime(c, redemption.ExpiredTime); !valid {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": msg})
			return
		}
		if maxRedemptionsProvided && !validateRedemptionMaxRedemptions(c, redemption.MaxRedemptions) {
			return
		}
		// If you add more fields, please also update redemption.Update()
		cleanRedemption.Name = redemption.Name
		cleanRedemption.Type = redemption.Type
		cleanRedemption.Quota = redemption.Quota
		cleanRedemption.SubscriptionPlanId = redemption.SubscriptionPlanId
		cleanRedemption.ExpiredTime = redemption.ExpiredTime
		if maxRedemptionsProvided {
			cleanRedemption.MaxRedemptions = redemption.MaxRedemptions
		}
		if !validateRegistrationRedemptionLimit(c, cleanRedemption.Type, cleanRedemption.MaxRedemptions) {
			return
		}
	}
	if statusOnly != "" {
		cleanRedemption.Status = redemption.Status
	}
	err = cleanRedemption.Update()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    cleanRedemption,
	})
	return
}

func DeleteInvalidRedemption(c *gin.Context) {
	rows, err := model.DeleteInvalidRedemptions()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    rows,
	})
	return
}

func validateExpiredTime(c *gin.Context, expired int64) (bool, string) {
	if expired != 0 && expired < common.GetTimestamp() {
		return false, i18n.T(c, i18n.MsgRedemptionExpireTimeInvalid)
	}
	return true, ""
}

func bindRedemptionPayload(c *gin.Context) (model.Redemption, bool, error) {
	var redemption model.Redemption
	body, err := c.GetRawData()
	if err != nil {
		return redemption, false, err
	}
	if err := common.Unmarshal(body, &redemption); err != nil {
		return redemption, false, err
	}
	var raw map[string]interface{}
	if err := common.Unmarshal(body, &raw); err != nil {
		return redemption, false, err
	}
	_, maxRedemptionsProvided := raw["max_redemptions"]
	return redemption, maxRedemptionsProvided, nil
}

func validateRedemptionMaxRedemptions(c *gin.Context, maxRedemptions int) bool {
	if maxRedemptions < 0 {
		common.ApiError(c, errors.New("兑换次数不能小于0"))
		return false
	}
	return true
}

func validateRegistrationRedemptionLimit(c *gin.Context, redemptionType string, maxRedemptions int) bool {
	if redemptionType == model.RedemptionTypeRegistration && maxRedemptions <= 0 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionRegistrationLimitPositive)
		return false
	}
	return true
}

func validateRedemptionTypePayload(c *gin.Context, redemption *model.Redemption) bool {
	if redemption == nil {
		common.ApiError(c, errors.New("无效的兑换码"))
		return false
	}
	redemption.Type = model.NormalizeRedemptionType(redemption.Type)
	if !model.IsValidRedemptionType(redemption.Type) {
		common.ApiError(c, errors.New("无效的兑换码类型"))
		return false
	}
	switch redemption.Type {
	case model.RedemptionTypeQuota:
		if redemption.Quota <= 0 {
			common.ApiError(c, errors.New("额度必须大于0"))
			return false
		}
		redemption.SubscriptionPlanId = 0
	case model.RedemptionTypeSubscription:
		if redemption.SubscriptionPlanId <= 0 {
			common.ApiError(c, errors.New("请选择套餐"))
			return false
		}
		plan, err := model.GetSubscriptionPlanById(redemption.SubscriptionPlanId)
		if err != nil || plan == nil {
			common.ApiError(c, errors.New("套餐不存在"))
			return false
		}
		if !plan.Enabled {
			common.ApiError(c, errors.New("套餐已禁用"))
			return false
		}
		redemption.Quota = 0
	case model.RedemptionTypeRegistration:
		redemption.Quota = 0
		redemption.SubscriptionPlanId = 0
	}
	return true
}
