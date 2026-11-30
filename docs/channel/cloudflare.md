# Cloudflare Workers AI 渠道

- 渠道类型：`Cloudflare`（type 39），默认 Base URL：`https://api.cloudflare.com`，Bearer 鉴权，`other` 填 Account ID。
- 模型清单由 `GET /client/v4/accounts/{account_id}/ai/models/search?per_page=200&include_deprecated=true` 获取。手动"获取模型列表"返回完整目录；定时检测用"在售模型 ∪ 已配置在渠道里的待下线模型"，所以废弃模型不会被当作新增候选，也不会因为不在在售清单里被误报成"上游已删除"。
- OpenAI 兼容端点：`/ai/v1/chat/completions`、`/ai/v1/embeddings`、`/ai/v1/responses`，三者都返回真实 usage（含 `prompt_tokens_details.cached_tokens`），计费直接取上游值。
- Responses 仅 `@cf/openai/gpt-oss-*` 且必须非流式：其他模型或流式请求返回错误，由渠道级 Responses→Chat 降级路径接管。
- `/v1/systemone` 原生透传：clef 系列（`clef`/`clef-flash`/`clef-omni`）与 clairic 的请求体按字节转发到 `/ai/run/{model}`，响应剥掉 `result` 信封后按 TypeSafe System One 形状输出，计费用 `input_tokens`/`output_tokens`。
  - clef 的 schema 只接受短名（`clef`、`clef-flash`），出站前会把 `@cf/cloudflare/clef` 改写为 `clef`。
- 文生图：`/v1/images/generations` 映射到 `/ai/run/{model}` 的 `{prompt}`，响应取 `result.image`；客户端要 `response_format=url` 时给出等价的 data URI。`@cf/black-forest-labs/flux-2-*` 只收 multipart 图片编辑入参，纯 prompt 请求直接报错。
- 语音合成：`/v1/audio/speech` 映射为 Aura 的 `{text, speaker, encoding, container}`，`response_format` 按 `mp3`/`opus`/`aac`/`flac`/`linear16` 映射，上游音频二进制原样回传。
- 语音转写：`/v1/audio/transcriptions` 只支持 whisper 系列（裸音频字节 + `result.text`）；Deepgram 系列（`nova-3`、`flux`）在 Workers AI 上是实时或多 part 端点，HTTP 转写路径直接报错。
- rerank：`/v1/rerank` 把 `documents` 映射为 bge-reranker 的 `contexts`，`result.response` 回填为 `results[{index, relevance_score}]`。
- 模型测试页的"自动检测"按上游 task 选端点：Text Generation→chat（clef/clairic→typesafe）、Embeddings→embeddings、Text-to-Image→images/generations、Text-to-Speech→audio/speech、ASR→audio/transcriptions、bge-reranker→rerank；快照外的模型按名称特征回落。TTS 测试不发送 OpenAI 内置音色（`alloy` 等），交给 Aura 默认值。
- 不支持：legacy completions（`/v1/completions`）、Claude 入站、Gemini 入站。前缀缓存可通过渠道 `header_override` 加 `x-session-affinity`，容量排队可用 `header_override` 之外的 `options.rejectIfBusy` 在原生请求体里透传。
