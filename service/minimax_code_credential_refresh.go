package service

// MiniMax Code 渠道凭证：JSON OAuth key 解析、刷新与落库。

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

type MiniMaxCodeOAuthKey struct {
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type,omitempty"`
	Scope        string `json:"scope,omitempty"`
	Subject      string `json:"subject,omitempty"`
	AccountID    string `json:"account_id,omitempty"`
	Email        string `json:"email,omitempty"`
	UserName     string `json:"user_name,omitempty"`
	Region       string `json:"region,omitempty"`
	GroupID      string `json:"group_id,omitempty"`
	UserID       string `json:"user_id,omitempty"`
	LastRefresh  string `json:"last_refresh,omitempty"`
	Expired      string `json:"expired,omitempty"`
	Type         string `json:"type,omitempty"`
	AuthRequired bool   `json:"auth_required,omitempty"`
}

func ParseMiniMaxCodeOAuthKey(raw string) (*MiniMaxCodeOAuthKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("empty oauth key")
	}
	var key MiniMaxCodeOAuthKey
	if err := common.Unmarshal([]byte(raw), &key); err != nil {
		return nil, errors.New("invalid oauth key json")
	}
	if strings.TrimSpace(key.AccessToken) == "" {
		return nil, errors.New("oauth key missing access_token")
	}
	return &key, nil
}

func (k *MiniMaxCodeOAuthKey) Marshal() (string, error) {
	encoded, err := common.Marshal(k)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

type MiniMaxCodeCredentialRefreshOptions struct {
	ResetCaches bool
}

var (
	miniMaxCodeCredentialRefreshGroup singleflight.Group
	errMiniMaxCodeAuthRequired        = errors.New("minimax code credential requires reauthorization")
)

type miniMaxCodeCredentialRefreshResult struct {
	resetCaches sync.Once
}

// RefreshMiniMaxCodeChannelCredential 刷新渠道访问令牌并回写数据库。
func RefreshMiniMaxCodeChannelCredential(ctx context.Context, channelID int, opts MiniMaxCodeCredentialRefreshOptions) (*MiniMaxCodeOAuthKey, *model.Channel, error) {
	_, oauthKey, err := loadMiniMaxCodeCredentialChannel(channelID)
	if err != nil {
		return nil, nil, err
	}
	if oauthKey.AuthRequired {
		return nil, nil, errMiniMaxCodeAuthRequired
	}

	region := normalizeMiniMaxCodeRegion(oauthKey.Region)
	refreshToken := strings.TrimSpace(oauthKey.RefreshToken)
	authorizationKey := miniMaxCodeCredentialAuthorizationKey(region, refreshToken)
	shared, err, _ := miniMaxCodeCredentialRefreshGroup.Do(authorizationKey, func() (any, error) {
		return refreshMiniMaxCodeCredentialGeneration(ctx, channelID, region, refreshToken)
	})
	if err != nil {
		return nil, nil, err
	}

	result := shared.(*miniMaxCodeCredentialRefreshResult)
	if opts.ResetCaches {
		result.resetCaches.Do(model.InitChannelCache)
	}

	ch, currentKey, err := loadMiniMaxCodeCredentialChannel(channelID)
	if err != nil {
		return nil, nil, err
	}
	if currentKey.AuthRequired {
		return nil, nil, errMiniMaxCodeAuthRequired
	}
	return currentKey, ch, nil
}

func miniMaxCodeCredentialAuthorizationKey(region, refreshToken string) string {
	return normalizeMiniMaxCodeRegion(region) + "\x00" + strings.TrimSpace(refreshToken)
}

func loadMiniMaxCodeCredentialChannel(channelID int) (*model.Channel, *MiniMaxCodeOAuthKey, error) {
	ch, err := model.GetChannelById(channelID, true)
	if err != nil {
		return nil, nil, err
	}
	if ch == nil {
		return nil, nil, fmt.Errorf("channel not found")
	}
	if ch.Type != constant.ChannelTypeMiniMaxCode {
		return nil, nil, fmt.Errorf("channel type is not supported for credential refresh")
	}
	if ch.ChannelInfo.IsMultiKey {
		return nil, nil, errors.New("credential refresh does not support multi-key channels")
	}

	oauthKey, err := ParseMiniMaxCodeOAuthKey(strings.TrimSpace(ch.Key))
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(oauthKey.RefreshToken) == "" {
		return nil, nil, fmt.Errorf("refresh_token is required to refresh credential")
	}
	return ch, oauthKey, nil
}

func refreshMiniMaxCodeCredentialGeneration(ctx context.Context, channelID int, region, refreshToken string) (*miniMaxCodeCredentialRefreshResult, error) {
	ch, oauthKey, err := loadMiniMaxCodeCredentialChannel(channelID)
	if err != nil {
		return nil, err
	}
	if oauthKey.AuthRequired {
		return nil, errMiniMaxCodeAuthRequired
	}
	if strings.TrimSpace(oauthKey.RefreshToken) != refreshToken {
		return &miniMaxCodeCredentialRefreshResult{}, nil
	}
	if normalizeMiniMaxCodeRegion(oauthKey.Region) != region {
		return nil, errors.New("credential region changed during refresh")
	}

	refreshCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	grant, err := RefreshMiniMaxCodeToken(refreshCtx, ch.GetSetting().Proxy, region, refreshToken)
	if err != nil {
		if isMiniMaxCodeInvalidGrant(err) {
			if _, markErr := updateMiniMaxCodeCredentialGroup(region, refreshToken, nil, 0, nil); markErr != nil {
				return nil, errors.Join(err, fmt.Errorf("mark minimax code credential authorization required: %w", markErr))
			}
		}
		return nil, err
	}

	applyMiniMaxCodeTokenGrant(oauthKey, grant, time.Now())
	var identity *MiniMaxCodeIdentity
	if strings.TrimSpace(oauthKey.GroupID) == "" || strings.TrimSpace(oauthKey.UserID) == "" {
		identity = tryMiniMaxCodeIdentity(refreshCtx, ch, oauthKey)
	}
	if _, err := updateMiniMaxCodeCredentialGroup(region, refreshToken, grant, channelID, identity); err != nil {
		return nil, err
	}
	return &miniMaxCodeCredentialRefreshResult{}, nil
}

func applyMiniMaxCodeTokenGrant(oauthKey *MiniMaxCodeOAuthKey, grant *MiniMaxCodeTokenGrant, now time.Time) {
	oauthKey.AccessToken = grant.AccessToken
	oauthKey.RefreshToken = grant.RefreshToken
	oauthKey.Scope = firstNonEmpty(grant.Scope, oauthKey.Scope)
	oauthKey.Subject = firstNonEmpty(grant.Subject, oauthKey.Subject)
	oauthKey.AccountID = firstNonEmpty(grant.AccountID, oauthKey.AccountID)
	oauthKey.LastRefresh = now.Format(time.RFC3339)
	oauthKey.Expired = grant.ExpiresAt.Format(time.RFC3339)
	if strings.TrimSpace(oauthKey.Type) == "" {
		oauthKey.Type = "minimax_code"
	}
	oauthKey.AuthRequired = false
}

func isMiniMaxCodeInvalidGrant(err error) bool {
	var oauthErr *miniMaxCodeOAuthError
	return errors.As(err, &oauthErr) && oauthErr.HTTPStatus == http.StatusBadRequest && oauthErr.Code == "invalid_grant"
}

func updateMiniMaxCodeCredentialGroup(region, refreshToken string, grant *MiniMaxCodeTokenGrant, sourceChannelID int, identity *MiniMaxCodeIdentity) (bool, error) {
	var channelIDs []int
	if err := model.DB.Model(&model.Channel{}).
		Where("type = ?", constant.ChannelTypeMiniMaxCode).
		Order("id asc").
		Pluck("id", &channelIDs).Error; err != nil {
		return false, err
	}
	sort.Ints(channelIDs)

	locks := make([]*sync.Mutex, 0, len(channelIDs))
	for _, channelID := range channelIDs {
		lock := model.GetChannelPollingLock(channelID)
		lock.Lock()
		locks = append(locks, lock)
	}
	defer func() {
		for i := len(locks) - 1; i >= 0; i-- {
			locks[i].Unlock()
		}
	}()

	updated := false
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var channels []*model.Channel
		if err := tx.Where("type = ?", constant.ChannelTypeMiniMaxCode).Order("id asc").Find(&channels).Error; err != nil {
			return err
		}

		now := time.Now()
		for _, ch := range channels {
			if ch == nil || ch.ChannelInfo.IsMultiKey {
				continue
			}
			oauthKey, err := ParseMiniMaxCodeOAuthKey(strings.TrimSpace(ch.Key))
			if err != nil || normalizeMiniMaxCodeRegion(oauthKey.Region) != region || strings.TrimSpace(oauthKey.RefreshToken) != refreshToken {
				continue
			}

			if grant == nil {
				if oauthKey.AuthRequired {
					continue
				}
				oauthKey.AuthRequired = true
			} else {
				applyMiniMaxCodeTokenGrant(oauthKey, grant, now)
				if ch.Id == sourceChannelID && identity != nil {
					oauthKey.GroupID = firstNonEmpty(oauthKey.GroupID, identity.GroupID)
					oauthKey.UserID = firstNonEmpty(oauthKey.UserID, identity.RealUserID)
				}
			}

			encoded, err := oauthKey.Marshal()
			if err != nil {
				return err
			}
			result := tx.Model(&model.Channel{}).
				Where(map[string]any{"id": ch.Id, "type": constant.ChannelTypeMiniMaxCode, "key": ch.Key}).
				Update("key", encoded)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("channel %d credential changed during refresh", ch.Id)
			}
			updated = true
		}
		return nil
	})
	return updated, err
}

func tryMiniMaxCodeIdentity(ctx context.Context, ch *model.Channel, oauthKey *MiniMaxCodeOAuthKey) *MiniMaxCodeIdentity {
	identityCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	client, err := NewMiniMaxCodeAccountClient(ch.GetSetting().Proxy, oauthKey.Region, oauthKey.AccessToken, oauthKey.UserID)
	if err != nil {
		return nil
	}
	identity, err := client.FetchMiniMaxCodeIdentity(identityCtx)
	if err != nil {
		return nil
	}
	return identity
}
