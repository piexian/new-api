package volcengine

// ModelList 对齐方舟"模型列表"（https://www.volcengine.com/docs/82379/1330310）当前在售模型。
var ModelList = []string{
	// 豆包 Agent/Coding Plan 默认模型
	"ark-code-latest",
	// 文本生成
	"doubao-seed-evolving",
	"doubao-seed-2-1-pro-260915",
	"doubao-seed-2-1-lite-260915",
	"doubao-seed-2-1-turbo-260628",
	"doubao-seed-2-1-pro-260628",
	"doubao-seed-2-0-lite-260428",
	"doubao-seed-2-0-mini-260428",
	"doubao-seed-2-0-pro-260215", // 2027-01-22 下线
	"doubao-seed-character-260628",
	"doubao-seed-character-251128",
	"doubao-seed-translation-250915",
	"glm-5-3-flash-260828",
	"glm-5-2-260617",
	"kimi-k3-1-pro-261024",
	"deepseek-v4-1-flash-261017",
	"deepseek-v4-1-flash-260910",
	"deepseek-v4-1-flash-economy-261017",
	"deepseek-v4-pro-ga-260813",
	"deepseek-v4-flash-ga-260731",
	// 视频生成
	"doubao-seedance-2-5-260628",
	"doubao-seedance-2-5-flash-261115",
	"doubao-seedance-2-0-260128",
	"doubao-seedance-2-0-fast-260128",
	"doubao-seedance-2-0-mini-260615",
	// 图片生成
	"doubao-seedream-5-5-261028",
	"doubao-seedream-5-0-pro-260628",
	"doubao-seedream-5-0-flash-260915",
	"doubao-seedream-4-0-260415", // 同时支持 doubao-seedream-4-0-20260415
	// 3D 生成
	"doubao-seed3d-2-0-260328",
	"hyper3d-gen2-260112",
	"hitem3d-2-0-251223",
	// 向量化
	"doubao-embedding-vision-251215",
}

var ChannelName = "volcengine"
