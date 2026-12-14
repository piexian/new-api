package relay

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel/fishaudio"
	"github.com/stretchr/testify/require"
)

func TestFishAudioAdaptorRegistration(t *testing.T) {
	apiType, ok := common.ChannelType2APIType(constant.ChannelTypeFishAudio)
	require.True(t, ok)
	require.Equal(t, constant.APITypeFishAudio, apiType)
	require.Equal(t, constant.FishAudioDefaultBaseURL, constant.ChannelBaseURLs[constant.ChannelTypeFishAudio])
	require.Equal(t, "Fish Audio", constant.GetChannelTypeName(constant.ChannelTypeFishAudio))

	adaptor := GetAdaptor(apiType)
	require.NotNil(t, adaptor)
	require.IsType(t, &fishaudio.Adaptor{}, adaptor)
	require.Equal(t, fishaudio.ChannelName, adaptor.GetChannelName())
	require.Equal(t, fishaudio.ModelList, adaptor.GetModelList())
}
