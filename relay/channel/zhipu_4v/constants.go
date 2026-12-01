package zhipu_4v

var ModelList = []string{
	// 与 docs.bigmodel.cn 模型概览 / API 定价(2026-11)对齐,只收录对话与向量模型:
	// glm-5.3 / glm-5.3-flash 为 Coding Plan 当前下发主力。
	"glm-5.3", "glm-5.3-flash", "glm-5.3-flashx", "glm-5.3-flashx-legal",
	"glm-5.2", "glm-5.1", "glm-5-turbo", "glm-5",
	"glm-4.7", "glm-4.7-flash", "glm-4.7-flashx",
	"glm-4.6", "glm-4.5", "glm-4.5-air", "glm-4.5-airx", "glm-4.5-flash",
	"glm-4-plus", "glm-4-air-250414", "glm-4-airx", "glm-4-long", "glm-4-assistant",
	"glm-4-flashx-250414", "glm-4-flash-250414",
	// 视觉理解
	"glm-5v-turbo", "glm-4.6v", "glm-4.6v-flash", "glm-4.6v-flashx", "glm-4.5v",
	"glm-4v-plus-0111", "glm-4v-flash", "glm-4.1v-thinking-flash", "glm-4.1v-thinking-flashx",
	"glm-ocr",
	// 向量
	"embedding-3", "embedding-2",
}

var ChannelName = "zhipu_4v"
