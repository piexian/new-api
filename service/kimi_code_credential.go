package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

type KimiCodeOAuthKey struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type,omitempty"`
	Scope        string `json:"scope,omitempty"`
	ExpiresAt    int64  `json:"expires_at"`
	ExpiresIn    int64  `json:"expires_in,omitempty"`
	Region       string `json:"region,omitempty"`
	DeviceID     string `json:"device_id,omitempty"`
	LastRefresh  string `json:"last_refresh,omitempty"`
	AuthRequired bool   `json:"auth_required,omitempty"`
	Type         string `json:"type,omitempty"`
}

var (
	ErrKimiCodeAuthRequired        = errors.New("kimi code credential requires reauthorization")
	kimiCodeCredentialRefreshGroup singleflight.Group
)

func ParseKimiCodeOAuthKey(raw string) (*KimiCodeOAuthKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("empty oauth key")
	}
	var key KimiCodeOAuthKey
	if err := common.Unmarshal([]byte(raw), &key); err != nil {
		return nil, errors.New("invalid oauth key json")
	}
	if strings.TrimSpace(key.AccessToken) == "" {
		return nil, errors.New("oauth key missing access_token")
	}
	if key.ExpiresAt == 0 {
		key.ExpiresAt = kimiCodeJWTExpiry(key.AccessToken)
	}
	return &key, nil
}

func (k *KimiCodeOAuthKey) Marshal() (string, error) {
	encoded, err := common.Marshal(k)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func kimiCodeJWTExpiry(accessToken string) int64 {
	parts := strings.Split(strings.TrimSpace(accessToken), ".")
	if len(parts) != 3 || parts[1] == "" {
		return 0
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := common.Unmarshal(raw, &claims); err != nil || claims.Exp <= 0 {
		return 0
	}
	return claims.Exp
}

// KimiCodeRefreshThresholdSeconds 官方默认阈值：max(300, floor(expiresIn*0.5))。
func KimiCodeRefreshThresholdSeconds(expiresIn int64) int64 {
	if expiresIn > 0 {
		if half := expiresIn / 2; half > 300 {
			return half
		}
	}
	return 300
}

func ShouldRefreshKimiCodeToken(key *KimiCodeOAuthKey, now time.Time) bool {
	if key == nil || key.ExpiresAt == 0 {
		return false
	}
	return key.ExpiresAt-now.Unix() < KimiCodeRefreshThresholdSeconds(key.ExpiresIn)
}

// RefreshKimiCodeChannelCredential 手动/后台触发渠道凭证刷新；AuthRequired 凭证拒绝刷新。
func RefreshKimiCodeChannelCredential(ctx context.Context, channelID int, force bool) (*KimiCodeOAuthKey, *model.Channel, error) {
	ch, key, err := loadKimiCodeChannelCredential(channelID)
	if err != nil {
		return nil, nil, err
	}
	if key.AuthRequired {
		return nil, nil, ErrKimiCodeAuthRequired
	}
	region := kimiCodeChannelRegion(ch, key)
	resolved, err := resolveKimiCodeCredential(ctx, ch.GetSetting().Proxy, region, key.DeviceID, key.RefreshToken, channelID, force)
	if err != nil {
		return nil, nil, err
	}

	freshCh, freshKey, loadErr := loadKimiCodeChannelCredential(channelID)
	if loadErr == nil && freshKey != nil && !freshKey.AuthRequired {
		return freshKey, freshCh, nil
	}
	encoded, err := resolved.Marshal()
	if err != nil {
		return nil, nil, err
	}
	chCopy := *ch
	chCopy.Key = encoded
	return resolved, &chCopy, nil
}

// EnsureFreshKimiCodeChannelCredential 请求路径零网络快路径 + 必要时合并刷新，临时失败回退未过期 access_token。
// EnsureFreshKimiCodeChannelCredential 请求路径零网络/零 DB 快路径 + 必要时合并刷新，临时失败回退未过期 access_token。
func EnsureFreshKimiCodeChannelCredential(ctx context.Context, channelID int, rawKey string) (*KimiCodeOAuthKey, string, error) {
	rawKey = strings.TrimSpace(rawKey)
	var ch *model.Channel
	key, parseErr := ParseKimiCodeOAuthKey(rawKey)
	// 未过期凭证直接信任调用方缓存；仅在缺失、解析失败、待重授权或临近过期时读库取最新 key。
	if channelID > 0 && (parseErr != nil || key.AuthRequired || ShouldRefreshKimiCodeToken(key, time.Now())) {
		if loaded, err := model.GetChannelById(channelID, true); err == nil && loaded != nil && loaded.Type == constant.ChannelTypeKimiCode {
			if dbKey, dbParseErr := ParseKimiCodeOAuthKey(loaded.Key); dbParseErr == nil {
				ch = loaded
				key = dbKey
			}
		}
	}
	if key == nil {
		if parseErr != nil {
			return nil, "", parseErr
		}
		return nil, "", errors.New("empty kimi code credential")
	}
	return ensureFreshKimiCodeKey(ctx, ch, key)
}

func ensureFreshKimiCodeKey(ctx context.Context, ch *model.Channel, key *KimiCodeOAuthKey) (*KimiCodeOAuthKey, string, error) {
	channelID := 0
	proxyURL := ""
	baseURL := ""
	if ch != nil {
		channelID = ch.Id
		proxyURL = ch.GetSetting().Proxy
		baseURL = ch.GetBaseURL()
	}
	if key.AuthRequired {
		return nil, "", ErrKimiCodeAuthRequired
	}
	now := time.Now()
	if !ShouldRefreshKimiCodeToken(key, now) {
		encoded, err := key.Marshal()
		return key, encoded, err
	}

	region := RegionFromKimiCodeBaseURL(baseURL, key.Region)
	resolved, err := resolveKimiCodeCredential(ctx, proxyURL, region, key.DeviceID, key.RefreshToken, channelID, false)
	if err == nil && resolved != nil {
		encoded, marshalErr := resolved.Marshal()
		return resolved, encoded, marshalErr
	}
	if errors.Is(err, ErrKimiCodeAuthRequired) {
		return nil, "", err
	}
	// 临时失败回退：旧 access_token 尚未过期（留 30s 余量）时继续用旧 token，绝不拿死 refresh_token 打推理。
	if key.ExpiresAt == 0 || key.ExpiresAt > now.Unix()+30 {
		logger.LogWarn(ctx, fmt.Sprintf("kimicode credential refresh failed, falling back to unexpired access token: channel_id=%d error=%v", channelID, err))
		encoded, marshalErr := key.Marshal()
		return key, encoded, marshalErr
	}
	if err == nil {
		err = errors.New("kimi code credential refresh failed")
	}
	return nil, "", err
}

func resolveKimiCodeCredential(ctx context.Context, proxyURL, region, deviceID, refreshToken string, sourceChannelID int, force bool) (*KimiCodeOAuthKey, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil, errors.New("refresh_token is required to refresh kimi code credential")
	}
	region = normalizeKimiCodeRegion(region)
	groupKey := kimiCodeOAuthHost(region) + "\x00" + refreshToken
	value, err, _ := kimiCodeCredentialRefreshGroup.Do(groupKey, func() (any, error) {
		return resolveKimiCodeCredentialGroup(ctx, proxyURL, region, deviceID, refreshToken, sourceChannelID, force)
	})
	if err != nil {
		return nil, err
	}
	key, ok := value.(*KimiCodeOAuthKey)
	if !ok || key == nil {
		return nil, errors.New("kimi code credential refresh returned invalid result")
	}
	return key, nil
}

func resolveKimiCodeCredentialGroup(ctx context.Context, proxyURL, region, deviceID, refreshToken string, sourceChannelID int, force bool) (*KimiCodeOAuthKey, error) {
	now := time.Now()
	var templateKey *KimiCodeOAuthKey

	if sourceChannelID > 0 {
		_, srcKey, srcErr := loadKimiCodeChannelCredential(sourceChannelID)
		if srcErr != nil {
			return nil, srcErr
		}
		if srcKey.AuthRequired && !force {
			return nil, ErrKimiCodeAuthRequired
		}
		if strings.TrimSpace(srcKey.RefreshToken) != refreshToken {
			if strings.TrimSpace(srcKey.AccessToken) != "" {
				return srcKey, nil
			}
			return nil, errors.New("kimi code channel refresh_token changed during refresh")
		}
		if !force && !ShouldRefreshKimiCodeToken(srcKey, now) {
			return srcKey, nil
		}
		templateKey = srcKey
		if srcCh, chErr := model.GetChannelById(sourceChannelID, true); chErr == nil && srcCh != nil {
			if proxyURL == "" {
				proxyURL = srcCh.GetSetting().Proxy
			}
			region = kimiCodeChannelRegion(srcCh, srcKey)
		}
	}

	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	grant, refreshErr := RefreshKimiCodeToken(refreshCtx, proxyURL, region, refreshToken, deviceID)
	cancel()

	if refreshErr == nil {
		if _, err := updateKimiCodeCredentialGroup(region, refreshToken, grant, deviceID); err != nil {
			return nil, err
		}
		out := &KimiCodeOAuthKey{Region: region, DeviceID: SanitizeKimiCodeASCII(deviceID)}
		if templateKey != nil {
			*out = *templateKey
		}
		applyKimiCodeTokenGrant(out, grant, time.Now(), deviceID)
		return out, nil
	}

	if IsKimiCodeOAuthUnauthorized(refreshErr) {
		// 官方同款恢复逻辑：401/invalid_grant 可能源于其他实例已完成轮换，先复查 DB 再判死。
		if recovered := recoverRotatedKimiCodeCredential(sourceChannelID, region, refreshToken); recovered != nil {
			return recovered, nil
		}
		wrapped := fmt.Errorf("%w: %v", ErrKimiCodeAuthRequired, refreshErr)
		if _, markErr := updateKimiCodeCredentialGroup(region, refreshToken, nil, deviceID); markErr != nil {
			return nil, errors.Join(wrapped, fmt.Errorf("mark kimi code auth_required failed: %w", markErr))
		}
		return nil, wrapped
	}
	return nil, refreshErr
}

func recoverRotatedKimiCodeCredential(sourceChannelID int, region, oldRefreshToken string) *KimiCodeOAuthKey {
	if sourceChannelID <= 0 {
		return nil
	}
	ch, err := model.GetChannelById(sourceChannelID, true)
	if err != nil || ch == nil || ch.Type != constant.ChannelTypeKimiCode || ch.ChannelInfo.IsMultiKey {
		return nil
	}
	key, parseErr := ParseKimiCodeOAuthKey(ch.Key)
	if parseErr != nil || key.AuthRequired || strings.TrimSpace(key.AccessToken) == "" {
		return nil
	}
	rt := strings.TrimSpace(key.RefreshToken)
	if rt != "" && rt != oldRefreshToken && kimiCodeChannelRegion(ch, key) == region {
		return key
	}
	return nil
}
func loadKimiCodeChannelCredential(channelID int) (*model.Channel, *KimiCodeOAuthKey, error) {
	ch, err := model.GetChannelById(channelID, true)
	if err != nil || ch == nil {
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, errors.New("kimi code channel not found")
	}
	if ch.Type != constant.ChannelTypeKimiCode {
		return nil, nil, errors.New("channel type is not Kimi Code")
	}
	if ch.ChannelInfo.IsMultiKey {
		return nil, nil, errors.New("kimi code credential refresh does not support multi-key channels")
	}
	key, err := ParseKimiCodeOAuthKey(ch.Key)
	if err != nil {
		return nil, nil, err
	}
	return ch, key, nil
}

func kimiCodeChannelRegion(ch *model.Channel, key *KimiCodeOAuthKey) string {
	baseURL := ""
	if ch != nil {
		baseURL = ch.GetBaseURL()
	}
	keyRegion := ""
	if key != nil {
		keyRegion = key.Region
	}
	return RegionFromKimiCodeBaseURL(baseURL, keyRegion)
}

func applyKimiCodeTokenGrant(key *KimiCodeOAuthKey, grant *KimiCodeTokenGrant, now time.Time, fallbackDeviceID string) {
	key.AccessToken = grant.AccessToken
	key.RefreshToken = grant.RefreshToken
	key.TokenType = grant.TokenType
	if key.TokenType == "" {
		key.TokenType = "Bearer"
	}
	if grant.Scope != "" {
		key.Scope = grant.Scope
	}
	key.ExpiresAt = grant.ExpiresAt
	key.ExpiresIn = grant.ExpiresIn
	key.LastRefresh = now.Format(time.RFC3339)
	key.AuthRequired = false
	if strings.TrimSpace(key.Type) == "" {
		key.Type = "kimi_code"
	}
	if strings.TrimSpace(key.DeviceID) == "" {
		key.DeviceID = SanitizeKimiCodeASCII(fallbackDeviceID)
	}
}

// updateKimiCodeCredentialGroup 原子更新所有持有同一 (region, refreshToken) 的单 key 渠道。
// grant == nil 时标记 auth_required=true，否则轮换令牌并清 auth_required。
func updateKimiCodeCredentialGroup(region, oldRefreshToken string, grant *KimiCodeTokenGrant, deviceID string) (bool, error) {
	candidates, err := listKimiCodeChannels()
	if err != nil {
		return false, err
	}
	var channelIDs []int
	for _, ch := range candidates {
		if ch == nil || ch.ChannelInfo.IsMultiKey {
			continue
		}
		key, parseErr := ParseKimiCodeOAuthKey(ch.Key)
		if parseErr != nil || kimiCodeChannelRegion(ch, key) != region || strings.TrimSpace(key.RefreshToken) != oldRefreshToken {
			continue
		}
		channelIDs = append(channelIDs, ch.Id)
	}
	if len(channelIDs) == 0 {
		return false, nil
	}
	sort.Ints(channelIDs)

	locks := make([]*sync.Mutex, 0, len(channelIDs))
	for _, id := range channelIDs {
		lock := model.GetChannelPollingLock(id)
		lock.Lock()
		locks = append(locks, lock)
	}
	defer func() {
		for i := len(locks) - 1; i >= 0; i-- {
			locks[i].Unlock()
		}
	}()

	updated := false
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var channels []*model.Channel
		if err := tx.Where("type = ?", constant.ChannelTypeKimiCode).Order("id asc").Find(&channels).Error; err != nil {
			return err
		}
		now := time.Now()
		for _, ch := range channels {
			if ch == nil || ch.ChannelInfo.IsMultiKey {
				continue
			}
			key, parseErr := ParseKimiCodeOAuthKey(ch.Key)
			if parseErr != nil {
				continue
			}
			if kimiCodeChannelRegion(ch, key) != region || strings.TrimSpace(key.RefreshToken) != oldRefreshToken {
				continue
			}
			if grant == nil {
				key.AuthRequired = true
			} else {
				applyKimiCodeTokenGrant(key, grant, now, deviceID)
			}
			encoded, marshalErr := key.Marshal()
			if marshalErr != nil {
				return marshalErr
			}
			res := tx.Model(&model.Channel{}).
				Where("id = ? AND type = ? AND key = ?", ch.Id, constant.ChannelTypeKimiCode, ch.Key).
				Update("key", encoded)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return fmt.Errorf("kimi code channel %d credential changed during refresh", ch.Id)
			}
			updated = true
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if updated {
		safeInitKimiCodeChannelCache()
	}
	return updated, nil
}

func listKimiCodeChannels() ([]*model.Channel, error) {
	var channels []*model.Channel
	err := model.DB.Where("type = ?", constant.ChannelTypeKimiCode).Order("id asc").Find(&channels).Error
	return channels, err
}

func safeInitKimiCodeChannelCache() {
	defer func() {
		if r := recover(); r != nil {
			logger.LogWarn(context.Background(), fmt.Sprintf("kimicode InitChannelCache panic: %v", r))
		}
	}()
	model.InitChannelCache()
}
