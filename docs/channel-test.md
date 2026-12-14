# 渠道测试的模型选择

- 手动测试指定 `model` 时按指定模型测试，端点由 `endpoint_type` 或模型族推断。
- 未指定模型时依次使用：渠道的 `test_model`、渠道模型清单里第一个可对话的模型、清单里的首个模型（仅当渠道只配了媒体模型）。
- 自动测试沿用同一规则；只有媒体模型的渠道按模型族选择端点（图像、嵌入、重排序、语音合成、语音转写）。
- Gemini、Anthropic、Codex 等原生协议渠道保持渠道自身的端点判定，不做模型族推断，避免落到适配器不支持的 OpenAI 媒体端点上。
- 渠道没有配置任何模型时测试直接跳过：计入 `skipped`，不计失败，也不会触发自动禁用。
- 媒体模型识别与端点推断在 `common/channel_test_model.go` 与 `controller/channel-test.go` 中维护；新增渠道类型若模型族命名特殊，需同步补充。
- Decisions 模型自动使用对应原生端点；OpenAI `gpt-6-luna` 发送 `input` 与问题数组，NVIDIA `pplx-decider-*` 发送 `state` 与具名问题，二者均不支持流式测试。
