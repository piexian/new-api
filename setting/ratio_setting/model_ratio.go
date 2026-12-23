package ratio_setting

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
)

// from songquanpeng/one-api
const (
	USD2RMB = 7.3 // 暂定 1 USD = 7.3 RMB
	USD     = 500 // $0.002 = 1 -> $1 = 500
	RMB     = USD / USD2RMB
)

// modelRatio
// https://platform.openai.com/docs/models/model-endpoint-compatibility
// https://cloud.baidu.com/doc/WENXINWORKSHOP/s/Blfmc9dlf
// https://openai.com/pricing
// TODO: when a new api is enabled, check the pricing here
// 1 === $0.002 / 1K tokens
// 1 === ￥0.014 / 1k tokens

var defaultModelRatio = map[string]float64{
	//"midjourney":                50,
	"gpt-4-gizmo-*":  15,
	"gpt-4o-gizmo-*": 2.5,
	"gpt-4-all":      15,
	"gpt-4o-all":     15,
	"gpt-4":          15,
	//"gpt-4-0314":                   15, //deprecated
	"gpt-4-0613": 15,
	"gpt-4-32k":  30,
	//"gpt-4-32k-0314":               30, //deprecated
	"gpt-4-32k-0613":                          30,
	"gpt-4-1106-preview":                      5,    // $10 / 1M tokens
	"gpt-4-0125-preview":                      5,    // $10 / 1M tokens
	"gpt-4-turbo-preview":                     5,    // $10 / 1M tokens
	"gpt-4-vision-preview":                    5,    // $10 / 1M tokens
	"gpt-4-1106-vision-preview":               5,    // $10 / 1M tokens
	"chatgpt-4o-latest":                       2.5,  // $5 / 1M tokens
	"gpt-4o":                                  1.25, // $2.5 / 1M tokens
	"gpt-4o-audio-preview":                    1.25, // $2.5 / 1M tokens
	"gpt-4o-audio-preview-2024-10-01":         1.25, // $2.5 / 1M tokens
	"gpt-4o-2024-05-13":                       2.5,  // $5 / 1M tokens
	"gpt-4o-2024-08-06":                       1.25, // $2.5 / 1M tokens
	"gpt-4o-2024-11-20":                       1.25, // $2.5 / 1M tokens
	"gpt-4o-realtime-preview":                 2.5,
	"gpt-4o-realtime-preview-2024-10-01":      2.5,
	"gpt-4o-realtime-preview-2024-12-17":      2.5,
	"gpt-4o-mini-realtime-preview":            0.3,
	"gpt-4o-mini-realtime-preview-2024-12-17": 0.3,
	"gpt-4.1":                          1.0,  // $2 / 1M tokens
	"gpt-4.1-2025-04-14":               1.0,  // $2 / 1M tokens
	"gpt-4.1-mini":                     0.2,  // $0.4 / 1M tokens
	"gpt-4.1-mini-2025-04-14":          0.2,  // $0.4 / 1M tokens
	"gpt-4.1-nano":                     0.05, // $0.1 / 1M tokens
	"gpt-4.1-nano-2025-04-14":          0.05, // $0.1 / 1M tokens
	"gpt-image-1":                      2.5,  // $5 / 1M tokens
	"o1":                               7.5,  // $15 / 1M tokens
	"o1-2024-12-17":                    7.5,  // $15 / 1M tokens
	"o1-preview":                       7.5,  // $15 / 1M tokens
	"o1-preview-2024-09-12":            7.5,  // $15 / 1M tokens
	"o1-mini":                          0.55, // $1.1 / 1M tokens
	"o1-mini-2024-09-12":               0.55, // $1.1 / 1M tokens
	"o1-pro":                           75.0, // $150 / 1M tokens
	"o1-pro-2025-03-19":                75.0, // $150 / 1M tokens
	"o3-mini":                          0.55,
	"o3-mini-2025-01-31":               0.55,
	"o3-mini-high":                     0.55,
	"o3-mini-2025-01-31-high":          0.55,
	"o3-mini-low":                      0.55,
	"o3-mini-2025-01-31-low":           0.55,
	"o3-mini-medium":                   0.55,
	"o3-mini-2025-01-31-medium":        0.55,
	"o3":                               1.0,  // $2 / 1M tokens
	"o3-2025-04-16":                    1.0,  // $2 / 1M tokens
	"o3-pro":                           10.0, // $20 / 1M tokens
	"o3-pro-2025-06-10":                10.0, // $20 / 1M tokens
	"o3-deep-research":                 5.0,  // $10 / 1M tokens
	"o3-deep-research-2025-06-26":      5.0,  // $10 / 1M tokens
	"o4-mini":                          0.55, // $1.1 / 1M tokens
	"o4-mini-2025-04-16":               0.55, // $1.1 / 1M tokens
	"o4-mini-deep-research":            1.0,  // $2 / 1M tokens
	"o4-mini-deep-research-2025-06-26": 1.0,  // $2 / 1M tokens
	"gpt-4o-mini":                      0.075,
	"gpt-4o-mini-2024-07-18":           0.075,
	"gpt-4-turbo":                      5, // $0.01 / 1K tokens
	"gpt-4-turbo-2024-04-09":           5, // $0.01 / 1K tokens
	"gpt-4.5-preview":                  37.5,
	"gpt-4.5-preview-2025-02-27":       37.5,
	"gpt-5":                            0.625,
	"gpt-5-2025-08-07":                 0.625,
	"gpt-5-chat-latest":                0.625,
	"gpt-5-mini":                       0.125,
	"gpt-5-mini-2025-08-07":            0.125,
	"gpt-5-nano":                       0.025,
	"gpt-5-nano-2025-08-07":            0.025,
	// OpenAI 2026-11 定价(标准档、272K 内短上下文)
	"gpt-5-pro":                   7.5,   // $15/M in,$120/M out
	"gpt-5.1":                     0.625, // $1.25/M in,$10/M out
	"gpt-5.1-2025-11-13":          0.625,
	"gpt-5.2":                     0.875, // $1.75/M in,$14/M out
	"gpt-5.2-2025-12-11":          0.875,
	"gpt-5.2-pro":                 10.5, // $21/M in,$168/M out
	"gpt-5.2-pro-2025-12-11":      10.5,
	"gpt-5.3-codex":               0.875, // $1.75/M in,$14/M out
	"gpt-5-search-api":            0.625, // $1.25/M in,$10/M out
	"gpt-5-search-api-2025-10-14": 0.625,
	"gpt-5.4":                     1.25, // $2.5/M in,$15/M out
	"gpt-5.4-2026-03-05":          1.25,
	"gpt-5.4-pro":                 15, // $30/M in,$180/M out
	"gpt-5.4-pro-2026-03-05":      15,
	"gpt-5.4-mini":                0.375, // $0.75/M in,$4.5/M out
	"gpt-5.4-nano":                0.1,   // $0.2/M in,$1.25/M out
	"gpt-5.5":                     2.5,   // $5/M in,$30/M out
	"gpt-5.5-pro":                 15,    // $30/M in,$180/M out
	"gpt-5.6-sol":                 2.0,   // $4/M in,$20/M out(官方促销价至 2026-11-21)
	"gpt-5.6-terra":               1.0,   // $2/M in,$12/M out
	"gpt-5.6-luna":                0.1,   // $0.2/M in,$1.2/M out
	"gpt-5.6-cyber":               6.25,  // $12.5/M in,$75/M out
	"gpt-6-astra":                 5.0,   // $10/M in,$50/M out
	"gpt-6-sol":                   1.0,   // $2/M in,$10/M out
	"gpt-6.1-sol":                 1.0,   // $2/M in,$10/M out
	"gpt-6.1-terra":               0.5,   // $1/M in,$5/M out
	"gpt-6-luna":                  0.05,  // $0.1/M in,$0.5/M out
	"gpt-6-cyber":                 10.0,  // $20/M in,$100/M out
	"chat-latest":                 2.5,   // $5/M in,$30/M out
	"gpt-rosalind-research":       2.5,   // $5/M in,$25/M out
	"gpt-rosalind-discovery":      2.5,   // $5/M in,$25/M out
	"gpt-image-1.5":               2.5,   // 文本入 $5/M tokens,图像出 $32/M
	"gpt-image-2":                 2.5,   // 文本入 $5/M tokens,图像出 $30/M
	"gpt-image-2.5-sunburst":      2.5,
	"gpt-image-2.5-flare":         2.5,
	"gpt-image-2.6-sunburst":      2.5,
	"gpt-image-2.6-flare":         2.5,
	"agnes-1.5-flash":             0.035,
	"agnes-2.0-flash":             0.05,
	//"gpt-3.5-turbo-0301":           0.75, //deprecated
	"gpt-3.5-turbo":          0.25,
	"gpt-3.5-turbo-0613":     0.75,
	"gpt-3.5-turbo-16k":      1.5, // $0.003 / 1K tokens
	"gpt-3.5-turbo-16k-0613": 1.5,
	"gpt-3.5-turbo-instruct": 0.75, // $0.0015 / 1K tokens
	"gpt-3.5-turbo-1106":     0.5,  // $0.001 / 1K tokens
	"gpt-3.5-turbo-0125":     0.25,
	"babbage-002":            0.2, // $0.0004 / 1K tokens
	"davinci-002":            1,   // $0.002 / 1K tokens
	"text-ada-001":           0.2,
	"text-babbage-001":       0.25,
	"text-curie-001":         1,
	//"text-davinci-002":               10,
	//"text-davinci-003":               10,
	"text-davinci-edit-001":               10,
	"code-davinci-edit-001":               10,
	"whisper-1":                           15,  // $0.006 / minute -> $0.006 / 150 words -> $0.006 / 200 tokens -> $0.03 / 1k tokens
	"tts-1":                               7.5, // 1k characters -> $0.015
	"tts-1-1106":                          7.5, // 1k characters -> $0.015
	"tts-1-hd":                            15,  // 1k characters -> $0.03
	"tts-1-hd-1106":                       15,  // 1k characters -> $0.03
	"davinci":                             10,
	"curie":                               10,
	"text-embedding-3-small":              0.01,
	"text-embedding-3-large":              0.065,
	"text-embedding-ada-002":              0.05,
	"text-search-ada-doc-001":             10,
	"text-moderation-stable":              0.1,
	"text-moderation-latest":              0.1,
	"claude-3-haiku-20240307":             0.125, // $0.25 / 1M tokens
	"claude-3-5-haiku-20241022":           0.5,   // $1 / 1M tokens
	"claude-haiku-4-5-20251001":           0.5,   // $1 / 1M tokens
	"claude-3-sonnet-20240229":            1.5,   // $3 / 1M tokens
	"claude-3-5-sonnet-20240620":          1.5,
	"claude-3-5-sonnet-20241022":          1.5,
	"claude-3-7-sonnet-20250219":          1.5,
	"claude-3-7-sonnet-20250219-thinking": 1.5,
	"claude-sonnet-4-20250514":            1.5,
	"claude-sonnet-4-5-20250929":          1.5,
	"claude-opus-4-5-20251101":            2.5,
	"claude-opus-4-6":                     2.5,
	"claude-opus-4-6-max":                 2.5,
	"claude-opus-4-6-high":                2.5,
	"claude-opus-4-6-medium":              2.5,
	"claude-opus-4-6-low":                 2.5,
	"claude-opus-4-7":                     2.5,
	"claude-opus-4-7-max":                 2.5,
	"claude-opus-4-7-xhigh":               2.5,
	"claude-opus-4-7-high":                2.5,
	"claude-opus-4-7-medium":              2.5,
	"claude-opus-4-7-low":                 2.5,
	"claude-opus-4-8":                     2.5,
	"claude-opus-4-8-max":                 2.5,
	"claude-opus-4-8-xhigh":               2.5,
	"claude-opus-4-8-high":                2.5,
	"claude-opus-4-8-medium":              2.5,
	"claude-opus-4-8-low":                 2.5,
	// Claude 5.x/5.5 代(2026-11 定价)与 4.x -thinking/sonnet-4-6 存量补齐;
	// effort 后缀变体(-max/-xhigh/-high/-medium/-low)价格同基础模型。
	"claude-sonnet-4-20250514-thinking":         1.5,
	"claude-opus-4-20250514-thinking":           7.5,
	"claude-opus-4-1-20250805-thinking":         7.5,
	"claude-sonnet-4-5-20250929-thinking":       1.5,
	"claude-opus-4-5-20251101-thinking":         2.5,
	"claude-sonnet-4-6":                         1.5,
	"claude-opus-4-7-thinking":                  2.5,
	"claude-opus-4-8-thinking":                  2.5,
	"claude-opus-5-5":                           2,
	"claude-opus-5-5-max":                       2,
	"claude-opus-5-5-xhigh":                     2,
	"claude-opus-5-5-high":                      2,
	"claude-opus-5-5-medium":                    2,
	"claude-opus-5-5-low":                       2,
	"claude-opus-5-5-thinking":                  2,
	"claude-sonnet-5-5":                         1,
	"claude-sonnet-5-5-max":                     1,
	"claude-sonnet-5-5-xhigh":                   1,
	"claude-sonnet-5-5-high":                    1,
	"claude-sonnet-5-5-medium":                  1,
	"claude-sonnet-5-5-low":                     1,
	"claude-sonnet-5-5-thinking":                1,
	"claude-haiku-5-5":                          0.05,
	"claude-haiku-5-5-max":                      0.05,
	"claude-haiku-5-5-xhigh":                    0.05,
	"claude-haiku-5-5-high":                     0.05,
	"claude-haiku-5-5-medium":                   0.05,
	"claude-haiku-5-5-low":                      0.05,
	"claude-opus-5":                             2.5,
	"claude-opus-5-max":                         2.5,
	"claude-opus-5-xhigh":                       2.5,
	"claude-opus-5-high":                        2.5,
	"claude-opus-5-medium":                      2.5,
	"claude-opus-5-low":                         2.5,
	"claude-opus-5-thinking":                    2.5,
	"claude-sonnet-5":                           1,
	"claude-sonnet-5-max":                       1,
	"claude-sonnet-5-xhigh":                     1,
	"claude-sonnet-5-high":                      1,
	"claude-sonnet-5-medium":                    1,
	"claude-sonnet-5-low":                       1,
	"claude-sonnet-5-thinking":                  1,
	"claude-fable-5-2":                          4,
	"claude-fable-5-2-max":                      4,
	"claude-fable-5-2-xhigh":                    4,
	"claude-fable-5-2-high":                     4,
	"claude-fable-5-2-medium":                   4,
	"claude-fable-5-2-low":                      4,
	"claude-mythos-5-2":                         4,
	"claude-mythos-5-2-max":                     4,
	"claude-mythos-5-2-xhigh":                   4,
	"claude-mythos-5-2-high":                    4,
	"claude-mythos-5-2-medium":                  4,
	"claude-mythos-5-2-low":                     4,
	"claude-fable-5-1":                          5,
	"claude-fable-5-1-max":                      5,
	"claude-fable-5-1-xhigh":                    5,
	"claude-fable-5-1-high":                     5,
	"claude-fable-5-1-medium":                   5,
	"claude-fable-5-1-low":                      5,
	"claude-mythos-5-1":                         5,
	"claude-mythos-5-1-max":                     5,
	"claude-mythos-5-1-xhigh":                   5,
	"claude-mythos-5-1-high":                    5,
	"claude-mythos-5-1-medium":                  5,
	"claude-mythos-5-1-low":                     5,
	"claude-fable-5":                            5,
	"claude-fable-5-max":                        5,
	"claude-fable-5-xhigh":                      5,
	"claude-fable-5-high":                       5,
	"claude-fable-5-medium":                     5,
	"claude-fable-5-low":                        5,
	"claude-mythos-5":                           5,
	"claude-mythos-5-max":                       5,
	"claude-mythos-5-xhigh":                     5,
	"claude-mythos-5-high":                      5,
	"claude-mythos-5-medium":                    5,
	"claude-mythos-5-low":                       5,
	"claude-3-opus-20240229":                    7.5, // $15 / 1M tokens
	"claude-opus-4-20250514":                    7.5,
	"claude-opus-4-1-20250805":                  7.5,
	"ERNIE-4.0-8K":                              0.120 * RMB,
	"ERNIE-3.5-8K":                              0.012 * RMB,
	"ERNIE-3.5-8K-0205":                         0.024 * RMB,
	"ERNIE-3.5-8K-1222":                         0.012 * RMB,
	"ERNIE-Bot-8K":                              0.024 * RMB,
	"ERNIE-3.5-4K-0205":                         0.012 * RMB,
	"ERNIE-Speed-8K":                            0.004 * RMB,
	"ERNIE-Speed-128K":                          0.004 * RMB,
	"ERNIE-Lite-8K-0922":                        0.008 * RMB,
	"ERNIE-Lite-8K-0308":                        0.003 * RMB,
	"ERNIE-Tiny-8K":                             0.001 * RMB,
	"BLOOMZ-7B":                                 0.004 * RMB,
	"Embedding-V1":                              0.002 * RMB,
	"bge-large-zh":                              0.002 * RMB,
	"bge-large-en":                              0.002 * RMB,
	"tao-8k":                                    0.002 * RMB,
	"PaLM-2":                                    1,
	"gemini-1.5-pro-latest":                     1.25, // $3.5 / 1M tokens
	"gemini-1.5-flash-latest":                   0.075,
	"gemini-2.0-flash":                          0.05,
	"gemini-2.5-pro-exp-03-25":                  0.625,
	"gemini-2.5-pro-preview-03-25":              0.625,
	"gemini-2.5-pro":                            0.625,
	"gemini-2.5-flash-preview-04-17":            0.075,
	"gemini-2.5-flash-preview-04-17-thinking":   0.075,
	"gemini-2.5-flash-preview-04-17-nothinking": 0.075,
	"gemini-2.5-flash-preview-05-20":            0.075,
	"gemini-2.5-flash-preview-05-20-thinking":   0.075,
	"gemini-2.5-flash-preview-05-20-nothinking": 0.075,
	"gemini-2.5-flash-thinking-*":               0.075, // 用于为后续所有2.5 flash thinking budget 模型设置默认倍率
	"gemini-2.5-pro-thinking-*":                 0.625, // 用于为后续所有2.5 pro thinking budget 模型设置默认倍率
	"gemini-2.5-flash-lite-preview-thinking-*":  0.05,
	"gemini-2.5-flash-lite-preview-06-17":       0.05,
	"gemini-2.5-flash":                          0.15,
	"gemini-robotics-er-1.5-preview":            0.15,
	"gemini-embedding-001":                      0.075,
	"gemini-3-flash":                            0.75,  // $1.50/M input
	"gemini-3.1-flash-lite":                     0.125, // $0.25/M input
	"gemini-3.1-pro":                            1.0,   // $2.00/M input (≤200K)
	"gemini-3.5-flash":                          0.75,  // $1.50/M input
	"gemini-3.5-flash-lite":                     0.15,  // $0.30/M in,$2.50/M out
	"gemini-3.7-flash":                          0.375, // $0.75/M in,$3.75/M out(官方定价页无独立条目,采 models.dev/google)
	"gemini-3.6-flash":                          0.375, // $0.75/M in,$3.75/M out(2026 促销价,2027-01-01 起翻倍)
	"gemini-3.8-flash":                          0.375, // $0.75/M in,$3.75/M out(2026 促销价,2027-01-01 起翻倍)
	"gemini-3.8-flash-cyber":                    0.375, // 同 3.8 Flash 计费,门禁准入
	"gemini-4-carbon":                           1.0,   // $2/M in,$10/M out(官方定价页暂无条目,暂同 argon)
	"gemini-4-argon":                            1.0,   // $2/M in,$10/M out(2026 促销价,2026-12-01 起翻倍 $4/$20)
	"gemini-4-hydrogen":                         0.75,  // $1.5/M in,$7.5/M out
	"gemini-decision-1":                         0,     // 官方 Decisions API(Beta)未发布定价,免费层
	"gemini-nano-banana-2.1":                    0.75,  // $1.5/M in,text 出 $7.5/M,图像出 $30/M
	"gemini-3.8-flash-tts":                      0.25,  // $0.5/M 文本入,音频出 $9/M(2026 促销价,2027-01-01 起翻倍)
	"gemini-3.8-flash-lite-tts":                 0.25,  // $0.5/M 文本入,音频出 $6/M(2026 促销价,2027-01-01 起翻倍)
	"gemini-omni-1.2-flash":                     0.75,  // $1.5/M in,text 出 $9/M,视频出 $17.5/M
	"gemma-4-31b-it":                            0,     // 官方仅免费层,付费层未开放
	"gemma-4-26b-a4b-it":                        0,     // 官方仅免费层,付费层未开放
	"text-embedding-004":                        0.001,
	"chatglm_turbo":                             0.3572,     // ￥0.005 / 1k tokens
	"chatglm_pro":                               0.7143,     // ￥0.01 / 1k tokens
	"chatglm_std":                               0.3572,     // ￥0.005 / 1k tokens
	"chatglm_lite":                              0.1429,     // ￥0.002 / 1k tokens
	"glm-4":                                     7.143,      // ￥0.1 / 1k tokens
	"glm-4v":                                    0.05 * RMB, // ￥0.05 / 1k tokens
	"glm-4-alltools":                            0.1 * RMB,  // ￥0.1 / 1k tokens
	"glm-3-turbo":                               0.3572,
	"glm-4-plus":                                0.05 * RMB,
	"glm-4-0520":                                0.1 * RMB,
	"glm-4-air":                                 0.001 * RMB,
	"glm-4-airx":                                0.01 * RMB,
	"glm-4-long":                                0.001 * RMB,
	"glm-4-flash":                               0,
	"glm-4v-plus":                               0.01 * RMB,
	"qwen-turbo":                                0.8572, // ￥0.012 / 1k tokens
	"qwen-plus":                                 10,     // ￥0.14 / 1k tokens
	"text-embedding-v1":                         0.05,   // ￥0.0007 / 1k tokens
	"SparkDesk-v1.1":                            1.2858, // ￥0.018 / 1k tokens
	"SparkDesk-v2.1":                            1.2858, // ￥0.018 / 1k tokens
	"SparkDesk-v3.1":                            1.2858, // ￥0.018 / 1k tokens
	"SparkDesk-v3.5":                            1.2858, // ￥0.018 / 1k tokens
	"SparkDesk-v4.0":                            1.2858,
	"hunyuan":                                   7.143, // ¥0.1 / 1k tokens  // https://cloud.tencent.com/document/product/1729/97731#e0e6be58-60c8-469f-bdeb-6c264ce3b4d0
	// https://platform.lingyiwanwu.com/docs#-计费单元
	// 已经按照 7.2 来换算美元价格
	"yi-34b-chat-0205":       0.18,
	"yi-34b-chat-200k":       0.864,
	"yi-vl-plus":             0.432,
	"yi-large":               20.0 / 1000 * RMB,
	"yi-medium":              2.5 / 1000 * RMB,
	"yi-vision":              6.0 / 1000 * RMB,
	"yi-medium-200k":         12.0 / 1000 * RMB,
	"yi-spark":               1.0 / 1000 * RMB,
	"yi-large-rag":           25.0 / 1000 * RMB,
	"yi-large-turbo":         12.0 / 1000 * RMB,
	"yi-large-preview":       20.0 / 1000 * RMB,
	"yi-large-rag-preview":   25.0 / 1000 * RMB,
	"command":                0.5,
	"command-nightly":        0.5,
	"command-light":          0.5,
	"command-light-nightly":  0.5,
	"command-r":              0.25,
	"command-r-plus":         1.5,
	"command-r-08-2024":      0.075,
	"command-r-plus-08-2024": 1.25,
	"deepseek-chat":          0.15, // V3 旧名:上游路由至 deepseek-flash,按 Flash 峰价计费
	"deepseek-coder":         0.27 / 2,
	"deepseek-reasoner":      0.15, // V3 旧名:上游路由至 deepseek-flash(思考),按 Flash 峰价计费
	// MiniMax: https://platform.minimax.cn/docs/pricing/overview (December 2026 update)
	"MiniMax-M4":             5.00 / USD2RMB / 2,  // ¥5.00/M input
	"MiniMax-M4-Highspeed":   10.00 / USD2RMB / 2, // ¥10.00/M input
	"MiniMax-Internal-Model": 5.00 / USD2RMB / 2,  // ¥5.00/M input
	"MiniMax-M3.1-Flash":     1.00 / USD2RMB / 2,  // ¥1.00/M input
	"MiniMax-M3":             0.15,                // $0.30/M input (standard ≤512K)
	"DeepSeek-Flash":         0.15,                // MiniMax M Plan / Code 托管的大写模型 ID，同 deepseek-flash
	// MiniMax-M2 全系(M2.7/M2.5/M2.1/M2)官方 2026-11-18 正式下线
	"speech-2.8-hd":    0.35 * RMB, // ￥3.5 / 10K characters
	"speech-2.6-hd":    0.35 * RMB,
	"speech-02-hd":     0.35 * RMB,
	"speech-01-hd":     0.35 * RMB,
	"speech-2.8-turbo": 0.2 * RMB, // ￥2 / 10K characters
	"speech-2.6-turbo": 0.2 * RMB,
	"speech-02-turbo":  0.2 * RMB,
	"speech-01-turbo":  0.2 * RMB,
	// Perplexity online 模型对搜索额外收费，有需要应自行调整，此处不计入搜索费用
	"llama-3-sonar-small-32k-chat":   0.2 / 1000 * USD,
	"llama-3-sonar-small-32k-online": 0.2 / 1000 * USD,
	"llama-3-sonar-large-32k-chat":   1 / 1000 * USD,
	"llama-3-sonar-large-32k-online": 1 / 1000 * USD,
	// grok
	"grok-3-beta":            1.5,
	"grok-3-mini-beta":       0.15,
	"grok-2":                 1,
	"grok-2-vision":          1,
	"grok-beta":              2.5,
	"grok-vision-beta":       2.5,
	"grok-3-fast-beta":       2.5,
	"grok-3-mini-fast-beta":  0.3,
	"grok-4.3-auto":          0.625, // $1.25/M input
	"grok-4.3-expert":        0.625, // $1.25/M input
	"grok-4.3-fast":          0.625, // $1.25/M input
	"grok-build-0.1":         0.5,   // $1.00/M input
	"grok-composer-2.5-fast": 0.75,  // $1.50/M input
	// submodel
	"NousResearch/Hermes-4-405B-FP8":          0.8,
	"Qwen/Qwen3-235B-A22B-Thinking-2507":      0.6,
	"Qwen/Qwen3-Coder-480B-A35B-Instruct-FP8": 0.8,
	"Qwen/Qwen3-235B-A22B-Instruct-2507":      0.3,
	"zai-org/GLM-4.5-FP8":                     0.8,
	"openai/gpt-oss-120b":                     0.5,
	"deepseek-ai/DeepSeek-R1-0528":            0.8,
	"deepseek-ai/DeepSeek-R1":                 0.8,
	"deepseek-ai/DeepSeek-V3-0324":            0.8,
	"deepseek-ai/DeepSeek-V3.1":               0.8,
	// DeepSeek V4(2026-11 定价,峰谷双档取峰价;谷时半价经分层表达式配置)
	"deepseek-flash":    0.15,               // DeepSeek-V4.1-Flash-1017,peak $0.30/M in
	"deepseek-v4-flash": 0.15,               // 退役旧名,上游路由 Flash,按 Flash 价
	"deepseek-v4-pro":   0.66,               // peak $1.32/M in
	"deepseek-v3.2":     0.15,               // deprecated,映射至 Flash 价
	"deepseek-tts":      0.45 * USD / 10,    // $0.45/万字符(限时五折 $0.225),1 字符=1 计费 token
	"deepseek-asr":      0.116 * USD / 3600, // $0.116/小时,1 秒=1 计费 token
	// Kimi (官方 2026-11 定价;K2 系 2026-12 底退役,存量用户过渡保留)
	"kimi-k3.1-pro":           1.0,    // $2/M in,$10/M out
	"kimi-k3.1-pro-highspeed": 2.0,    // $4/M in,$20/M out
	"kimi-k3":                 1.5,    // $3/M in,$15/M out
	"kimi-k2.6":               0.475,  // $0.95/M in,$4/M out
	"kimi-k2.7-code":          0.4452, // ¥6.50/M input(~$0.89/M)
	"k3.2-flash":              0.137,  // ¥2/M in, ¥8/M out
	"kimi-k3.2-flash":         0.137,  // ¥2/M in, ¥8/M out
	"k3.1-pro":                1.0,    // 与 kimi-k3.1-pro 对齐
	"k3.1-pro-highspeed":      2.0,    // 与 kimi-k3.1-pro-highspeed 对齐
	"k3":                      1.5,    // 与 kimi-k3 对齐
	"k3-256k":                 1.5,    // 与 kimi-k3 对齐
	// GLM (June 2026)
	"glm-5":         0.411, // ¥6.00/M input
	"glm-5-turbo":   0.411, // ¥6.00/M input
	"glm-5.1":       0.411, // ¥6.00/M input (≤32K)
	"glm-5.2":       0.548, // ¥8.00/M input
	"glm-5.2-202k":  0.548, // ¥8.00/M input
	"glm-4.6v":      0.103, // ¥1.50/M input
	"glm-4.7-flash": 0.137, // ¥2.00/M input (was 0.05)
	// Doubao/ByteDance Seed (June 2026)
	"doubao-seed-evolving": 0.219, // ¥3.20/M input
	"doubao-1.5-pro":       0.219, // ¥3.20/M input
	"doubao-seed-1.8":      0.041, // ¥0.60/M input
	// Qwen3.5 (June 2026)
	"qwen3.5-397b-a17b": 0.082, // ¥1.20/M input
	"qwen3.5-122b-a10b": 0.055, // ¥0.80/M input
	// Nemotron 3 (June 2026)
	"nemotron-3-nano":      0.05,  // $0.10/M input
	"nemotron-3-nano-omni": 0.075, // $0.15/M input
	"nemotron-3-super":     0.115, // $0.23/M input
	"nemotron-3-ultra-t":   0.25,  // $0.50/M input
	// StepFun (June 2026)
	"step-3.5-flash-2603":    0.0925, // ¥1.35/M input
	"step-router-v1":         0.0342, // ¥0.50/M input
	"step-image-edit-2":      0.0685, // ¥1.00/M input (estimate)
	"stepaudio-2.5-asr":      0.685,  // ¥10.00/M input
	"stepaudio-2.5-chat":     0.685,  // ¥10.00/M input
	"stepaudio-2.5-realtime": 0.685,  // ¥10.00/M input
	"stepaudio-2.5-tts":      0.548,  // ¥8.00/M input
	// Mistral (https://docs.mistral.ai/inference/pricing, ratio = $/M input ÷ 2)
	// 旗舰 chat 模型
	"mistral-large-2512":      0.25, // $0.50/M input
	"mistral-large-latest":    0.25,
	"mistral-medium-3-5":      0.75, // $1.50/M input
	"mistral-medium-3":        0.75,
	"mistral-medium-latest":   0.75,
	"mistral-small-2603":      0.075, // $0.15/M input
	"mistral-small-latest":    0.075,
	"ministral-14b-2512":      0.1, // $0.20/M input
	"ministral-14b-latest":    0.1,
	"ministral-8b-2512":       0.075, // $0.15/M input
	"ministral-8b-latest":     0.075,
	"ministral-3b-2512":       0.05, // $0.10/M input
	"ministral-3b-latest":     0.05,
	"codestral-2508":          0.15, // $0.30/M input
	"codestral-latest":        0.15,
	"devstral-2512":           0.2, // $0.40/M input
	"devstral-latest":         0.2,
	"devstral-medium-latest":  0.2,
	"magistral-medium-2509":   1.0, // $2.00/M input
	"magistral-medium-latest": 1.0,
	"magistral-small-2509":    0.25, // $0.50/M input
	"magistral-small-latest":  0.25,
	"zai-glm-5-2":             0.7, // $1.40/M input
	// 旧世代 chat 模型
	"mistral-large-2411":          1.0, // $2.00/M input
	"mistral-medium-2508":         0.2, // $0.40/M input
	"mistral-medium-2505":         0.2,
	"devstral-medium-2507":        0.2,
	"mistral-small-2506":          0.05, // $0.10/M input
	"mistral-small-2503":          0.05,
	"mistral-small-2501":          0.05,
	"mistral-small-2409":          0.05,
	"labs-mistral-small-creative": 0.05,
	"devstral-small-2507":         0.05,
	"devstral-small-2505":         0.05,
	"devstral-small-latest":       0.05,
	"labs-devstral-small-2512":    0.05,
	"magistral-medium-2507":       1.0,
	"magistral-medium-2506":       1.0,
	"magistral-small-2507":        0.25,
	"magistral-small-2506":        0.25,
	"ministral-8b-2410":           0.05,  // $0.10/M input
	"ministral-3b-2410":           0.02,  // $0.04/M input
	"open-mistral-nemo":           0.075, // $0.15/M input
	"open-mistral-nemo-2407":      0.075,
	"codestral-2501":              0.15, // $0.30/M input
	"pixtral-large-2411":          1.0,  // $2.00/M input
	"pixtral-large-latest":        1.0,
	"pixtral-12b-2409":            0.075, // $0.15/M input
	// embedding 模型（仅有输入计费）
	"codestral-embed-2505": 0.075, // $0.15/M input
	"codestral-embed":      0.075,
	"mistral-embed-2312":   0.05, // $0.10/M input
	"mistral-embed":        0.05,
	// moderation / labs 免费模型
	"mistral-moderation-2603": 0,
	"labs-leanstral-1-5":      0,
	"labs-leanstral-2603":     0,
	"mistral-moderation-2411": 0.05, // $0.10/M input
	// OCR 按页计费，渠道侧约定 1 页 = 1000 prompt tokens，
	// 故官方 $x/1000 pages 等价于 $x/M tokens
	"mistral-ocr-4-1":    2, // $4/1000 pages
	"mistral-ocr-4":      2,
	"mistral-ocr-latest": 2,
	"mistral-ocr-4-0":    2,
	"mistral-ocr-2512":   1,   // $2/1000 pages
	"mistral-ocr-2505":   0.5, // $1/1000 pages
	// STT 按分钟计费，渠道侧约定 1 分钟 = 1000 tokens，
	// 故官方 $x/min 等价于 $(x*1000)/M tokens
	"voxtral-mini-2602":                       1.5, // $0.003/min
	"voxtral-mini-latest":                     1.5,
	"voxtral-mini-2507":                       1.0, // $0.002/min（chat 端点为 $0.04/M tokens，按主场景 STT 定价）
	"voxtral-mini-transcribe-realtime-2602":   3,   // $0.006/min
	"voxtral-mini-transcribe-realtime-latest": 3,
	"voxtral-small-2507":                      2.0, // $0.004/min（chat 端点为 $0.10/M tokens，按主场景 STT 定价）
	"voxtral-small-latest":                    2.0,
	// TTS 官方 $16/M chars（输入免费），渠道侧按音频分钟折算
	// completion tokens（1 分钟 = 1000），配合 completion ratio 10
	// 使输出侧约 $15/M tokens；0.75 的输入倍率近乎免费
	"voxtral-mini-tts-2603":   0.75,
	"voxtral-mini-tts-latest": 0.75,
	// Cohere (June 2026)
	"command-a-03-2025":      0.25, // $0.50/M input
	"command-a-plus-05-2026": 0.0,  // Free (until rate limits)
	// Meta Llama 4 (June 2026)
	"llama-4-maverick-17b-128e-instruct": 0.10, // $0.20/M input
	// SenseNova
	"sensenova-6.7-flash-lite": 0.0548, // ¥0.80/M input
	// Fish Audio (TTS 按输入 UTF-8 字节计费: 1 byte = 1 prompt token; ASR 按时长折算: 1 min = 1000 tokens)
	"s3-pro":           7.5,  // $15.00/M UTF-8 bytes
	"s3-pro-free":      0,    // Free
	"drama-3":          25.0, // $50.00/M UTF-8 bytes
	"s2.1-pro":         7.5,  // $15.00/M UTF-8 bytes
	"s2.1-pro-free":    0,    // Free (routed to s3-pro-free)
	"s2-pro":           7.5,  // $15.00/M UTF-8 bytes
	"s1":               7.5,  // $15.00/M UTF-8 bytes (deprecated, retiring 2026-12-31)
	"transcribe-2-pro": 0.5,  // $0.06/hr launch promo ($0.001/min; $0.16/hr from 2027-01-01)
	"transcribe-1-pro": 3.0,  // $0.36/hr ($0.006/min)
	"transcribe-1":     3.0,  // $0.36/hr ($0.006/min, deprecated, retiring 2026-12-31)
}

var defaultModelPrice = map[string]float64{
	"suno_music":                     0.1,
	"suno_lyrics":                    0.01,
	"music-3.0":                      0.137,   // MiniMax 音乐 ¥1/首(MiniMax Code 订阅经 MCP 生成)
	"deepseek-search":                0.00075, // $0.75/千次成功请求
	"deepseek-fetch":                 0.00075, // $0.75/千次成功请求
	"dall-e-3":                       0.04,
	"agnes-image-2.0-flash":          0,
	"agnes-image-2.1-flash":          0.003,
	"agnes-video-v2.0":               0.005,
	"agnes-video-2.5-flash":          0.025,
	"imagen-3.0-generate-002":        0.03,
	"black-forest-labs/flux-1.1-pro": 0.04,
	"gpt-4-gizmo-*":                  0.1,
	"mj_video":                       0.8,
	"mj_imagine":                     0.1,
	"mj_edits":                       0.1,
	"mj_variation":                   0.1,
	"mj_reroll":                      0.1,
	"mj_blend":                       0.1,
	"mj_modal":                       0.1,
	"mj_zoom":                        0.1,
	"mj_shorten":                     0.1,
	"mj_high_variation":              0.1,
	"mj_low_variation":               0.1,
	"mj_pan":                         0.1,
	"mj_inpaint":                     0,
	"mj_custom_zoom":                 0,
	"mj_describe":                    0.05,
	"mj_upscale":                     0.05,
	"swap_face":                      0.05,
	"mj_upload":                      0.05,
	"sora-2":                         0.3,
	"sora-2-pro":                     0.5,
	"gpt-4o-mini-tts":                0.3,
	"veo-3.0-generate-001":           0.4,
	"veo-3.0-fast-generate-001":      0.15,
	"veo-3.1-generate-preview":       0.4,
	"veo-3.1-fast-generate-preview":  0.15,
	"image-01":                       0.025 / USD2RMB,
	"image-01-live":                  0.025 / USD2RMB,
	// MiniMax H3-Image:文本输入 ¥15/M 基准;图片输入走 ImageRatio、图片输出走 completion
	"MiniMax-H3-Image":           15.00 / USD2RMB / 2,
	"MiniMax-H3-Image-Highspeed": 15.00 / USD2RMB / 2,
	// MiniMax H3 视频:基准 = 768P 每秒单价,时长/分辨率/输入素材经 EstimateBilling 乘数计价
	"MiniMax-H3":              0.50 / USD2RMB,
	"MiniMax-H3-Highspeed":    0.40 / USD2RMB,
	"MiniMax-H3-Lite":         0.26 / USD2RMB,
	"MiniMax-H3-Max":          0.50 / USD2RMB,
	"MiniMax-Hailuo-2.3":      2.00 / USD2RMB,
	"MiniMax-Hailuo-2.3-Fast": 1.35 / USD2RMB,
	"MiniMax-Hailuo-02":       2.00 / USD2RMB,
	"music-2.6":               1.00 / USD2RMB,
	"music-cover":             1.00 / USD2RMB,
	"music-2.6-free":          0,
	"music-cover-free":        0,
	"music_cover_preprocess":  0,
	"lyrics_generation":       0.05 / USD2RMB,
	// Grok Imagine (June 2026 pricing)
	"grok-imagine-image":             0.02, // ~$0.02/image (standard)
	"grok-imagine-image-quality":     0.07, // ~$0.07/image (quality/pro)
	"grok-imagine-image-edit":        0.05, // edit pricing
	"grok-imagine-video":             0.25, // ~$0.05-0.25/sec (1080p)
	"grok-imagine-video-1.5-preview": 0.30,
	// Seedance video
	"seedance-1.0-pro-fast": 0.09, // ~$0.09/sec
	"seedance-1.5-pro":      0.12, // ~$0.12/sec
	// Seedream image
	"doubao-seedream-4":   0.03, // ~¥0.22/image (~$0.03)
	"doubao-seedream-4.5": 0.035,
	// SenseNova
	"sensenova-u1-fast": 0.10, // image generation
}

var defaultAudioRatio = map[string]float64{
	"gpt-4o-audio-preview":         16,
	"gpt-4o-mini-audio-preview":    66.67,
	"gpt-4o-realtime-preview":      8,
	"gpt-4o-mini-realtime-preview": 16.67,
	"gpt-4o-mini-tts":              25,
}

var defaultAudioCompletionRatio = map[string]float64{
	"gpt-4o-realtime":      2,
	"gpt-4o-mini-realtime": 2,
	"gpt-4o-mini-tts":      1,
	"tts-1":                0,
	"tts-1-hd":             0,
	"tts-1-1106":           0,
	"tts-1-hd-1106":        0,
}

var modelPriceMap = types.NewRWMap[string, float64]()
var modelRatioMap = types.NewRWMap[string, float64]()
var completionRatioMap = types.NewRWMap[string, float64]()

var defaultCompletionRatio = map[string]float64{
	"gpt-4-gizmo-*":              2,
	"gpt-4o-gizmo-*":             3,
	"gpt-4-all":                  2,
	"gpt-image-1":                8,
	"gpt-image-1.5":              6.4, // $32/$5
	"gpt-image-2":                6,   // $30/$5
	"gpt-image-2.5-sunburst":     6,
	"gpt-image-2.5-flare":        6,
	"gpt-image-2.6-sunburst":     6,
	"gpt-image-2.6-flare":        6,
	"agnes-1.5-flash":            15.0 / 7.0,
	"agnes-2.0-flash":            2,
	"MiniMax-M4":                 4,
	"MiniMax-M4-Highspeed":       4,
	"MiniMax-Internal-Model":     4,
	"MiniMax-M3":                 4,
	"MiniMax-M3.1-Flash":         4,
	"DeepSeek-Flash":             4,
	"MiniMax-H3-Image":           5.0 / 3.0,  // 图片输出 ¥25/M = 文本输入 ¥15/M × 5/3
	"MiniMax-H3-Image-Highspeed": 10.0 / 3.0, // 图片输出 ¥50/M = 文本输入 ¥15/M × 10/3
	// Mistral 系（ministral 输出=输入，默认 1 无需配置）
	"codestral-2508":           3,
	"codestral-2501":           3,
	"codestral-latest":         3,
	"devstral-2512":            5,
	"devstral-latest":          5,
	"devstral-medium-latest":   5,
	"devstral-medium-2507":     5,
	"devstral-small-2505":      3,
	"devstral-small-2507":      3,
	"devstral-small-latest":    3,
	"labs-devstral-small-2512": 3,
	"magistral-medium-2509":    2.5,
	"magistral-medium-2507":    2.5,
	"magistral-medium-2506":    2.5,
	"magistral-medium-latest":  2.5,
	"magistral-small-2509":     3,
	"magistral-small-2507":     3,
	"magistral-small-2506":     3,
	"magistral-small-latest":   3,
	"pixtral-large-2411":       3,
	"pixtral-large-latest":     3,
	"zai-glm-5-2":              4.4 / 1.4,
	// Mistral TTS：输出按音频分钟折算（1 分钟 = 1000 tokens），
	// 官方 $16/M chars ≈ $15/M completion tokens，配合模型倍率 0.75
	"voxtral-mini-tts-2603":   10,
	"voxtral-mini-tts-latest": 10,
}

// InitRatioSettings initializes all model related settings maps
func InitRatioSettings() {
	modelPriceMap.AddAll(defaultModelPrice)
	modelRatioMap.AddAll(defaultModelRatio)
	completionRatioMap.AddAll(defaultCompletionRatio)
	cacheRatioMap.AddAll(defaultCacheRatio)
	createCacheRatioMap.AddAll(defaultCreateCacheRatio)
	imageRatioMap.AddAll(defaultImageRatio)
	audioRatioMap.AddAll(defaultAudioRatio)
	audioCompletionRatioMap.AddAll(defaultAudioCompletionRatio)
}

func GetModelPriceMap() map[string]float64 {
	return modelPriceMap.ReadAll()
}

func ModelPrice2JSONString() string {
	return modelPriceMap.MarshalJSONString()
}

func UpdateModelPriceByJSONString(jsonStr string) error {
	return types.LoadFromJsonStringWithCallback(modelPriceMap, jsonStr, InvalidateExposedDataCache)
}

// GetModelPrice 返回模型的价格，如果模型不存在则返回-1，false
func GetModelPrice(name string, printErr bool) (float64, bool) {
	name = FormatMatchingModelName(name)

	if price, ok := modelPriceMap.Get(name); ok {
		return price, true
	}

	if strings.HasSuffix(name, CompactModelSuffix) {
		price, ok := modelPriceMap.Get(CompactWildcardModelKey)
		if !ok {
			if printErr {
				common.SysError("model price not found: " + name)
			}
			return -1, false
		}
		return price, true
	}

	if printErr {
		common.SysError("model price not found: " + name)
	}
	return -1, false
}

func UpdateModelRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonStringWithCallback(modelRatioMap, jsonStr, InvalidateExposedDataCache)
}

// 处理带有思考预算的模型名称，方便统一定价
func handleThinkingBudgetModel(name, prefix, wildcard string) string {
	if strings.HasPrefix(name, prefix) && strings.Contains(name, "-thinking-") {
		return wildcard
	}
	return name
}

func GetModelRatio(name string) (float64, bool, string) {
	name = FormatMatchingModelName(name)

	ratio, ok := modelRatioMap.Get(name)
	if !ok {
		if strings.HasSuffix(name, CompactModelSuffix) {
			if wildcardRatio, ok := modelRatioMap.Get(CompactWildcardModelKey); ok {
				return wildcardRatio, true, name
			}
			//return 0, true, name
		}
		return 37.5, operation_setting.SelfUseModeEnabled, name
	}
	return ratio, true, name
}

func DefaultModelRatio2JSONString() string {
	jsonBytes, err := common.Marshal(defaultModelRatio)
	if err != nil {
		common.SysError("error marshalling model ratio: " + err.Error())
	}
	return string(jsonBytes)
}

func GetDefaultModelRatioMap() map[string]float64 {
	return defaultModelRatio
}

func GetDefaultModelPriceMap() map[string]float64 {
	return defaultModelPrice
}

func CompletionRatio2JSONString() string {
	return completionRatioMap.MarshalJSONString()
}

func UpdateCompletionRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonStringWithCallback(completionRatioMap, jsonStr, InvalidateExposedDataCache)
}

func GetCompletionRatio(name string) float64 {
	name = FormatMatchingModelName(name)

	if strings.Contains(name, "/") {
		if ratio, ok := completionRatioMap.Get(name); ok {
			return ratio
		}
	}
	hardCodedRatio, contain := getHardcodedCompletionModelRatio(name)
	if contain {
		return hardCodedRatio
	}
	if ratio, ok := completionRatioMap.Get(name); ok {
		return ratio
	}
	return hardCodedRatio
}

type CompletionRatioInfo struct {
	Ratio  float64 `json:"ratio"`
	Locked bool    `json:"locked"`
}

func GetCompletionRatioInfo(name string) CompletionRatioInfo {
	name = FormatMatchingModelName(name)

	if strings.Contains(name, "/") {
		if ratio, ok := completionRatioMap.Get(name); ok {
			return CompletionRatioInfo{
				Ratio:  ratio,
				Locked: false,
			}
		}
	}

	hardCodedRatio, locked := getHardcodedCompletionModelRatio(name)
	if locked {
		return CompletionRatioInfo{
			Ratio:  hardCodedRatio,
			Locked: true,
		}
	}

	if ratio, ok := completionRatioMap.Get(name); ok {
		return CompletionRatioInfo{
			Ratio:  ratio,
			Locked: false,
		}
	}

	return CompletionRatioInfo{
		Ratio:  hardCodedRatio,
		Locked: false,
	}
}

func getHardcodedCompletionModelRatio(name string) (float64, bool) {

	isReservedModel := strings.HasSuffix(name, "-all") || strings.HasSuffix(name, "-gizmo-*")
	if isReservedModel {
		return 2, false
	}

	// DeepSeek 2026-11 定价:flash 输出 $1.20/M = 输入 $0.30/M × 4,pro $3.96 = $1.32 × 3;
	// 前缀匹配覆盖 -none/-max 思考后缀变体
	if strings.HasPrefix(name, "deepseek-flash") || strings.HasPrefix(name, "deepseek-v4-flash") || strings.HasPrefix(name, "deepseek-v3.2") {
		return 4, false
	}
	if strings.HasPrefix(name, "deepseek-v4-pro") {
		return 3, false
	}
	if strings.HasPrefix(name, "gpt-") {
		if strings.HasPrefix(name, "gpt-4o") {
			if name == "gpt-4o-2024-05-13" {
				return 3, true
			}
			if strings.HasPrefix(name, "gpt-4o-mini-tts") {
				return 20, false
			}
			return 4, false
		}
		if strings.HasPrefix(name, "gpt-6") {
			return 5, false // astra $50/$10,sol/terra/luna/cyber 输出均为输入 5 倍
		}
		// gpt-5 匹配
		if strings.HasPrefix(name, "gpt-5") {
			if !strings.Contains(name, ".") {
				return 8, true
			}
			if strings.HasPrefix(name, "gpt-5.4") {
				if strings.HasPrefix(name, "gpt-5.4-nano") {
					return 6.25, true
				}
				return 6, true
			}
			if strings.HasPrefix(name, "gpt-5.1") || strings.HasPrefix(name, "gpt-5.2") || strings.HasPrefix(name, "gpt-5.3") {
				return 8, false // $10/$1.25、$14/$1.75
			}
			if strings.HasPrefix(name, "gpt-5.6-sol") {
				return 5, false // $20/$4
			}
			// gpt-5.5 and later models are unlocked
			return 6, false
		}
		// gpt-4.5-preview匹配
		if strings.HasPrefix(name, "gpt-4.5-preview") {
			return 2, true
		}
		if strings.HasPrefix(name, "gpt-rosalind") {
			return 5, false // $25/$5
		}
		if strings.HasPrefix(name, "gpt-4-turbo") || strings.HasSuffix(name, "gpt-4-1106") || strings.HasSuffix(name, "gpt-4-1105") {
			return 3, true
		}
		// 没有特殊标记的 gpt-4 模型默认倍率为 2
		return 2, false
	}
	if name == "chat-latest" {
		return 6, false // $30/$5
	}
	if strings.HasPrefix(name, "o1") || strings.HasPrefix(name, "o3") {
		return 4, true
	}
	if name == "chatgpt-4o-latest" {
		return 3, true
	}

	if strings.HasPrefix(name, "claude-") {
		// Claude 全系输出均为输入 5 倍(3 代至 5.5 代一致)
		return 5, true
	}

	if strings.HasPrefix(name, "gpt-3.5") {
		if name == "gpt-3.5-turbo" || strings.HasSuffix(name, "0125") {
			// https://openai.com/blog/new-embedding-models-and-api-updates
			// Updated GPT-3.5 Turbo model and lower pricing
			return 3, true
		}
		if strings.HasSuffix(name, "1106") {
			return 2, true
		}
		return 4.0 / 3.0, true
	}
	if strings.HasPrefix(name, "mistral-medium-") {
		// Medium 3.x/3.5 输出 $2.00~$7.50，对输入均为 5 倍
		return 5, true
	}
	if name == "mistral-small-2603" || name == "mistral-small-latest" {
		// Small 4.0 输出 $0.60，对输入 $0.15 为 4 倍；旧版 small 均为 3 倍
		return 4, true
	}
	if strings.HasPrefix(name, "mistral-") {
		return 3, true
	}
	lowerModelName := strings.ToLower(name)
	if strings.HasPrefix(lowerModelName, "k3.2-flash") || strings.HasPrefix(lowerModelName, "kimi-k3.2-flash") {
		return 4, true // ¥8/M out / ¥2/M in = 4 倍
	}
	if strings.HasPrefix(lowerModelName, "k3.1-pro") || lowerModelName == "k3" || lowerModelName == "k3-256k" {
		return 5, false // 不带 kimi- 前缀的 k3.1-pro / k3.1-pro-highspeed
	}
	if strings.HasPrefix(name, "kimi-k3.1") {
		return 5, false // k3.1-pro $2/$10、k3.1-pro-highspeed $4/$20,输出均为输入 5 倍
	}
	if strings.HasPrefix(name, "kimi-k3") {
		return 5, false // $3/M in,$15/M out
	}
	if strings.HasPrefix(name, "kimi-k2.7-code") {
		return 4, false // ¥6.5/M in,¥26/M out
	}
	if strings.HasPrefix(name, "kimi-k2.6") {
		return 4.21, false // $0.95/M in,$4/M out
	}
	if strings.HasPrefix(name, "gemini-") {
		if strings.HasPrefix(name, "gemini-1.5") {
			return 4, true
		} else if strings.HasPrefix(name, "gemini-2.0") {
			return 4, true
		} else if strings.HasPrefix(name, "gemini-2.5-pro") { // 移除preview来增加兼容性，这里假设正式版的倍率和preview一致
			return 8, false
		} else if strings.HasPrefix(name, "gemini-2.5-flash") { // 处理不同的flash模型倍率
			if strings.HasPrefix(name, "gemini-2.5-flash-preview") {
				if strings.HasSuffix(name, "-nothinking") {
					return 4, false
				}
				return 3.5 / 0.15, false
			}
			if strings.HasPrefix(name, "gemini-2.5-flash-lite") {
				return 4, false
			}
			return 2.5 / 0.3, false
		} else if strings.HasPrefix(name, "gemini-robotics-er-1.5") {
			return 2.5 / 0.3, false
		} else if strings.HasPrefix(name, "gemini-3-pro") {
			if strings.HasPrefix(name, "gemini-3-pro-image") {
				return 60, false
			}
			return 6, false
		} else if strings.HasPrefix(name, "gemini-3.8-flash-tts") {
			return 18, false // $0.5/M 文本入,音频出 $9/M
		} else if strings.HasPrefix(name, "gemini-4") {
			return 5, false // $2/M in,$10/M out(argon 现价;carbon 官方未定价暂同 argon)
		} else if strings.HasPrefix(name, "gemini-nano-banana-2") {
			return 5, false // $1.5/M in,text 出 $7.5/M
		} else if strings.HasPrefix(name, "gemini-3.5-flash-lite") {
			return 25.0 / 3.0, false // $0.3/M in,$2.5/M out
		} else if strings.HasPrefix(name, "gemini-omni") {
			return 6, false // $1.5/M in,text 出 $9/M
		} else if strings.HasPrefix(name, "gemini-3.8") || strings.HasPrefix(name, "gemini-3.6") {
			return 5, false // $0.75/M in,$3.75/M out
		}
		return 4, false
	}
	if strings.HasPrefix(name, "command") {
		switch name {
		case "command-r":
			return 3, true
		case "command-r-plus":
			return 5, true
		case "command-r-08-2024":
			return 4, true
		case "command-r-plus-08-2024":
			return 4, true
		default:
			return 4, false
		}
	}
	// hint 只给官方上4倍率，由于开源模型供应商自行定价，不对其进行补全倍率进行强制对齐
	if strings.HasPrefix(name, "ERNIE-Speed-") {
		return 2, true
	} else if strings.HasPrefix(name, "ERNIE-Lite-") {
		return 2, true
	} else if strings.HasPrefix(name, "ERNIE-Character") {
		return 2, true
	} else if strings.HasPrefix(name, "ERNIE-Functions") {
		return 2, true
	}
	switch name {
	case "llama2-70b-4096":
		return 0.8 / 0.64, true
	case "llama3-8b-8192":
		return 2, true
	case "llama3-70b-8192":
		return 0.79 / 0.59, true
	}
	return 1, false
}

func GetAudioRatio(name string) float64 {
	name = FormatMatchingModelName(name)
	if ratio, ok := audioRatioMap.Get(name); ok {
		return ratio
	}
	return 1
}

func GetAudioCompletionRatio(name string) float64 {
	name = FormatMatchingModelName(name)
	if ratio, ok := audioCompletionRatioMap.Get(name); ok {
		return ratio
	}
	return 1
}

func ContainsAudioRatio(name string) bool {
	name = FormatMatchingModelName(name)
	_, ok := audioRatioMap.Get(name)
	return ok
}

func ContainsAudioCompletionRatio(name string) bool {
	name = FormatMatchingModelName(name)
	_, ok := audioCompletionRatioMap.Get(name)
	return ok
}

func ModelRatio2JSONString() string {
	return modelRatioMap.MarshalJSONString()
}

var defaultImageRatio = map[string]float64{
	"gpt-image-1":                2,
	"gpt-image-1.5":              2,
	"gpt-image-2":                2,
	"gpt-image-2.5-sunburst":     2,
	"gpt-image-2.5-flare":        2,
	"gpt-image-2.6-sunburst":     2,
	"gpt-image-2.6-flare":        2,
	"MiniMax-H3-Image":           2.0 / 3.0, // 图片输入 ¥10/M = 文本输入 ¥15/M × 2/3
	"MiniMax-H3-Image-Highspeed": 4.0 / 3.0, // 图片输入 ¥20/M = 文本输入 ¥15/M × 4/3
}
var imageRatioMap = types.NewRWMap[string, float64]()
var audioRatioMap = types.NewRWMap[string, float64]()
var audioCompletionRatioMap = types.NewRWMap[string, float64]()

func ImageRatio2JSONString() string {
	return imageRatioMap.MarshalJSONString()
}

func UpdateImageRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonString(imageRatioMap, jsonStr)
}

func GetImageRatio(name string) (float64, bool) {
	ratio, ok := imageRatioMap.Get(name)
	if !ok {
		return 1, false // Default to 1 if not found
	}
	return ratio, true
}

func AudioRatio2JSONString() string {
	return audioRatioMap.MarshalJSONString()
}

func UpdateAudioRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonStringWithCallback(audioRatioMap, jsonStr, InvalidateExposedDataCache)
}

func AudioCompletionRatio2JSONString() string {
	return audioCompletionRatioMap.MarshalJSONString()
}

func UpdateAudioCompletionRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonStringWithCallback(audioCompletionRatioMap, jsonStr, InvalidateExposedDataCache)
}

func GetModelRatioCopy() map[string]float64 {
	return modelRatioMap.ReadAll()
}

func GetModelPriceCopy() map[string]float64 {
	return modelPriceMap.ReadAll()
}

func GetCompletionRatioCopy() map[string]float64 {
	return completionRatioMap.ReadAll()
}

func GetImageRatioCopy() map[string]float64 {
	return imageRatioMap.ReadAll()
}

func GetAudioRatioCopy() map[string]float64 {
	return audioRatioMap.ReadAll()
}

func GetAudioCompletionRatioCopy() map[string]float64 {
	return audioCompletionRatioMap.ReadAll()
}

// 转换模型名，减少渠道必须配置各种带参数模型
func FormatMatchingModelName(name string) string {

	if strings.HasPrefix(name, "gemini-2.5-flash-lite") {
		name = handleThinkingBudgetModel(name, "gemini-2.5-flash-lite", "gemini-2.5-flash-lite-thinking-*")
	} else if strings.HasPrefix(name, "gemini-2.5-flash") {
		name = handleThinkingBudgetModel(name, "gemini-2.5-flash", "gemini-2.5-flash-thinking-*")
	} else if strings.HasPrefix(name, "gemini-2.5-pro") {
		name = handleThinkingBudgetModel(name, "gemini-2.5-pro", "gemini-2.5-pro-thinking-*")
	}

	if strings.HasPrefix(name, "gpt-4-gizmo") {
		name = "gpt-4-gizmo-*"
	}
	if strings.HasPrefix(name, "gpt-4o-gizmo") {
		name = "gpt-4o-gizmo-*"
	}
	return name
}

// result: 倍率or价格， usePrice， exist
func GetModelRatioOrPrice(model string) (float64, bool, bool) { // price or ratio
	price, usePrice := GetModelPrice(model, false)
	if usePrice {
		return price, true, true
	}
	modelRatio, success, _ := GetModelRatio(model)
	if success {
		return modelRatio, false, true
	}
	return 37.5, false, false
}
