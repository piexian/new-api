package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/bytedance/gopkg/util/gopool"
)

const (
	kimiCodeRefreshTickInterval = 1 * time.Minute
	kimiCodeRefreshBatchSize    = 200
	kimiCodeRefreshTaskTimeout  = 30 * time.Second
)

var (
	kimiCodeRefreshTaskOnce    sync.Once
	kimiCodeRefreshTaskRunning atomic.Bool
)

// StartKimiCodeCredentialAutoRefreshTask 主节点每分钟巡检临近过期阈值（默认约 450s）的凭证。
func StartKimiCodeCredentialAutoRefreshTask() {
	kimiCodeRefreshTaskOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		gopool.Go(func() {
			logger.LogInfo(context.Background(), fmt.Sprintf("kimi code credential auto-refresh task started: tick=%s", kimiCodeRefreshTickInterval))
			ticker := time.NewTicker(kimiCodeRefreshTickInterval)
			defer ticker.Stop()
			runKimiCodeCredentialAutoRefreshOnce()
			for range ticker.C {
				runKimiCodeCredentialAutoRefreshOnce()
			}
		})
	})
}

func runKimiCodeCredentialAutoRefreshOnce() {
	if !kimiCodeRefreshTaskRunning.CompareAndSwap(false, true) {
		return
	}
	defer kimiCodeRefreshTaskRunning.Store(false)

	ctx := context.Background()
	seenAuthorizations := make(map[string]struct{})
	now := time.Now()
	offset := 0
	refreshed := 0

	for {
		var channels []*model.Channel
		err := model.DB.
			Where("type = ? AND (status = ? OR status = ?)",
				constant.ChannelTypeKimiCode,
				common.ChannelStatusEnabled,
				common.ChannelStatusAutoDisabled,
			).
			Order("id asc").
			Limit(kimiCodeRefreshBatchSize).
			Offset(offset).
			Find(&channels).Error
		if err != nil {
			logger.LogError(ctx, fmt.Sprintf("kimi code credential auto-refresh query failed: %v", err))
			return
		}
		if len(channels) == 0 {
			break
		}
		offset += kimiCodeRefreshBatchSize

		for _, ch := range channels {
			if ch == nil || ch.ChannelInfo.IsMultiKey {
				continue
			}
			oauthKey, err := ParseKimiCodeOAuthKey(ch.Key)
			if err != nil || strings.TrimSpace(oauthKey.RefreshToken) == "" || oauthKey.AuthRequired {
				continue
			}
			if !ShouldRefreshKimiCodeToken(oauthKey, now) {
				continue
			}
			region := kimiCodeChannelRegion(ch, oauthKey)
			refreshToken := strings.TrimSpace(oauthKey.RefreshToken)
			groupKey := kimiCodeOAuthHost(region) + "\x00" + refreshToken
			if _, seen := seenAuthorizations[groupKey]; seen {
				continue
			}
			seenAuthorizations[groupKey] = struct{}{}

			refreshCtx, cancel := context.WithTimeout(ctx, kimiCodeRefreshTaskTimeout)
			newKey, _, err := RefreshKimiCodeChannelCredential(refreshCtx, ch.Id, false)
			cancel()
			if err != nil {
				logger.LogWarn(ctx, fmt.Sprintf("kimi code credential auto-refresh failed: channel_id=%d error=%v", ch.Id, err))
				continue
			}
			refreshed++
			logger.LogInfo(ctx, fmt.Sprintf("kimi code credential auto-refresh succeeded: channel_id=%d expires_at=%d", ch.Id, newKey.ExpiresAt))
		}
	}
	if refreshed > 0 && common.DebugEnabled {
		logger.LogDebug(ctx, fmt.Sprintf("kimi code credential auto-refresh finished: refreshed=%d", refreshed))
	}
}
