package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/require"
)

func TestConvertChannelToMultiKeyRejectsKimiCodeAndPreservesKey(t *testing.T) {
	db := setupChannelStatusTestDB(t)
	// Pretty-printed multi-line OAuth JSON like official kimi-code.json.
	oauthJSON := "{\n  \"access_token\": \"at_guard\",\n  \"refresh_token\": \"rt_guard\",\n  \"expires_at\": 1999999999\n}"
	ch := Channel{
		Name:   "kimi-code-guard",
		Type:   constant.ChannelTypeKimiCode,
		Key:    oauthJSON,
		Status: common.ChannelStatusEnabled,
	}
	require.NoError(t, db.Create(&ch).Error)

	for attempt := 0; attempt < 2; attempt++ {
		_, err := ConvertChannelToMultiKey(ch.Id)
		require.Error(t, err, "Kimi Code channel must never be converted to multi-key")

		var got Channel
		require.NoError(t, db.First(&got, ch.Id).Error)
		require.False(t, got.ChannelInfo.IsMultiKey, "IsMultiKey must stay false after rejected conversion")
		require.Equal(t, oauthJSON, got.Key, "OAuth JSON key must never be rewritten by rejected conversion")
	}

	// Control: normal OpenAI channel conversion still works.
	normal := Channel{
		Name:   "openai-convert-control",
		Type:   constant.ChannelTypeOpenAI,
		Key:    "sk-normal-key",
		Status: common.ChannelStatusEnabled,
	}
	require.NoError(t, db.Create(&normal).Error)
	converted, err := ConvertChannelToMultiKey(normal.Id)
	require.NoError(t, err)
	require.True(t, converted.ChannelInfo.IsMultiKey)
}
