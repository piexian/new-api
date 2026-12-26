package controller

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type runtimeLogResponse struct {
	Status   logger.SinkStats `json:"status"`
	Items    []logger.Event   `json:"items"`
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

func GetRuntimeLogs(c *gin.Context) {
	page := positiveQueryInt(c, "page", 1)
	pageSize := positiveQueryInt(c, "page_size", 50)
	if pageSize > 100 {
		pageSize = 100
	}
	if page > 100000 {
		page = 100000
	}

	status := logger.RuntimeLogSinkStats()
	store := model.GetRuntimeLogStore()
	response := runtimeLogResponse{
		Status:   status,
		Items:    []logger.Event{},
		Page:     page,
		PageSize: pageSize,
	}
	if store == nil {
		common.ApiSuccess(c, response)
		return
	}

	filter := model.RuntimeLogFilter{
		StartMS:    queryUnixMillis(c.Query("start_timestamp")),
		EndMS:      queryUnixMillis(c.Query("end_timestamp")),
		Level:      strings.ToUpper(strings.TrimSpace(c.Query("level"))),
		Category:   strings.TrimSpace(c.Query("category")),
		RequestID:  strings.TrimSpace(c.Query("request_id")),
		ModelName:  strings.TrimSpace(c.Query("model_name")),
		Keyword:    strings.TrimSpace(c.Query("keyword")),
		InstanceID: strings.TrimSpace(c.Query("instance_id")),
		UserID:     queryInt(c.Query("user_id")),
		ChannelID:  queryInt(c.Query("channel_id")),
		StatusCode: queryInt(c.Query("status_code")),
		MinRepeat:  queryInt(c.Query("min_repeat")),
	}
	items, total, err := store.Query(c.Request.Context(), filter, (page-1)*pageSize, pageSize)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	response.Items = items
	response.Total = total
	common.ApiSuccess(c, response)
}

func queryInt(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 0 {
		return 0
	}
	return parsed
}

func positiveQueryInt(c *gin.Context, name string, fallback int) int {
	value := queryInt(c.Query(name))
	if value < 1 {
		return fallback
	}
	return value
}

func queryUnixMillis(value string) int64 {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0
	}
	if parsed < 1_000_000_000_000 {
		return parsed * 1000
	}
	return parsed
}
