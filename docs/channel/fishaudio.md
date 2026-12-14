# Fish Audio 渠道

- 渠道类型：`Fish Audio`（type 82），默认 Base URL：`https://api.fish.audio`，Bearer 鉴权；渠道地址末尾若误带 `/compat/v1` 或 `/v1`，网关会自动剥离后拼接原生端点路径。
- 上游采用 Fish Audio 原生接口而非 `/compat/v1`：模型名通过 HTTP 请求头 `model` 传递（自动移除可选的 `fish-audio/` 前缀），完整保留 `s3-pro`、`s3-pro-free`、`drama-3`、`s2.1-pro`、`s2.1-pro-free`、`s2-pro`、`s1`、`transcribe-2-pro`、`transcribe-1-pro` 与 `transcribe-1`。
- 语音合成（OpenAI `POST /v1/audio/speech` -> 上游 `POST /v1/tts`）：
  - `input` 映射为 `text`；对于非 `s1` 模型，OpenAI `instructions` 会转换为内联 `[tag]` 前缀写入 `text`。
  - `voice` 映射为 `reference_id`：留空、`default` 或 OpenAI 预设音色名（`alloy`、`echo`、`fable`、`onyx`、`nova`、`shimmer` 等）时不传 `reference_id` 而使用 Fish Audio 默认音色；英文逗号分隔的多个 ID 会转为字符串数组以适配多角色对话。
  - `response_format` 映射为 `format`（支持 `mp3`、`wav`、`pcm`、`opus`，`pcm16` 映射为 `pcm` 并默认 `sample_rate=24000`，`ogg` 映射为 `opus`，其他回落 `mp3`）；`speed` 映射到 `prosody.speed`（钳位于 `[0.5, 2.0]`）。
  - 其余 Fish 原生扩展字段（`temperature`、`top_p`、`chunk_length`、`normalize`、`sample_rate`、`mp3_bitrate`、`opus_bitrate`、`latency`、`prosody`、`max_new_tokens`、`repetition_penalty`、`min_chunk_length`、`condition_on_previous_chunks`、`early_stop_threshold`、`features`、`pronunciation_dictionary`、`language`、`reference_id`、`references`）可通过请求体顶层或 `metadata` 按白名单透传。
  - 客户端传 `stream_format: "sse"` 时，网关将上游音频流分片 base64 封装为 OpenAI SSE 事件（`speech.audio.delta` 与含 `usage` 的 `speech.audio.done`）；未传或为 `audio` 时直接流式返回二进制音频。
  - 计费按提交到 `/v1/tts` 的输入 `text` UTF-8 字节数计算（1 UTF-8 byte = 1 prompt token），不依赖易受 Fish 流式 WAV 占位头影响的本地音频时长解析。
- 语音转写（OpenAI `POST /v1/audio/transcriptions` -> 上游 `POST /v1/asr`）：
  - 网关将表单字段 `file` 转换为上游必需字段 `audio`，透传 `language`、`ignore_timestamps`、`tag_audio_events`、`diarize`、`num_speakers`、`min_speakers`、`max_speakers`、`text_format`、`verbatim`、`keyterms`，并在请求 `verbose_json`/`srt`/`vtt` 或时间戳粒度时自动下发 `ignore_timestamps=false`。
  - 响应自动转换为 OpenAI `json`、`text`、`verbose_json`、`srt` 或 `vtt` 格式，按返回时长折算计费（1 分钟 = 1000 tokens）。
- 能力边界与模型目录：不支持 Chat、Responses、Claude Messages、Gemini、Embeddings、Rerank、图像生成与 `/v1/audio/translations`；上游无 OpenAI `/v1/models` 端点，渠道模型拉取与巡检返回内置模型列表。
