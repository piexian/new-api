package agnes

import agneschannel "github.com/QuantumNous/new-api/relay/channel/agnes"

const (
	ChannelName       = agneschannel.ChannelName
	ModelVideoV20     = agneschannel.ModelVideoV20
	ModelVideo25Flash = agneschannel.ModelVideo25Flash
)

var ModelList = []string{
	ModelVideoV20,     // 旧版视频模型, 官方文档已不再列出, 保留兼容
	"agnes-video-2.5", // 视频2.5, 官方文档当前模型 ID
	ModelVideo25Flash, // 视频2.5极速版
}
