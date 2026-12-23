# Kimi Code 渠道

- 渠道类型：`Kimi Code`（type 83），默认 Base URL：`https://api.kimi.com/coding`（海外站 `https://api.kimi.ai/coding`），推荐不带 `/v1`（带 `/v1` 也会自动归一化）。仅支持单密钥模式。
- 原生协议：OpenAI Chat（`/v1/chat/completions`）、OpenAI Responses（`/v1/responses`）、Claude Messages（`/v1/messages`）三种协议均可直传上游，支持 `stream_options.include_usage`；不支持 Gemini、Embeddings、Rerank、图像/音频、`responses/compact`、`input_tokens` 与 `count_tokens`（上游无原生 `count_tokens` 端点，网关明确拒绝不转发）。
- 官方默认模型列表：`k3.2-flash`、`k3.1-pro`、`k3.1-pro-highspeed`、`k3`、`k3-256k`、`kimi-for-coding`、`kimi-for-coding-highspeed`。`k3.2-flash` 默认模型倍率 `0.137`、补全倍率 `4`、缓存倍率 `0.02`（对齐官方定价 ¥2/¥8/缓存命中 ¥0.04 每百万 token）。

## OAuth 登录与凭证刷新

- 凭证存于渠道 `key`，格式兼容官方 `~/.kimi-code/credentials/kimi-code.json`（`access_token`、`refresh_token`、`expires_at` 秒级时间戳、`expires_in`、`scope`、`token_type`），并附带网关字段 `region`（`cn`/`global`）、`device_id`、`last_refresh`、`auth_required`。只填写 OAuth 凭证时请求以 `Authorization: Bearer <access_token>` 调用。
- 管理端支持官方设备码 OAuth 流程（RFC 8628，公开 client_id）：国内 `https://auth.kimi.com`，海外 `https://auth.kimi.ai`：
  - 新建渠道或编辑抽屉内点击「OAuth 设备登录」生成凭证并填入表单，保存渠道后生效；
  - 渠道行菜单「重新授权」直接更新已保存渠道的凭证。
  - 也支持直接粘贴官方 `kimi-code.json`；注意粘贴本机 CLI 凭证会与本地 CLI 共享 `refresh_token`，轮换时可能互相失效。
- 请求头自动携带官方 CLI 身份头（`User-Agent: kimi-code-cli/2.11.0`、`X-Msh-*`），并用 `ProtectedRequestHeaders` 保护凭证与身份头不被 `header_override` 覆盖。
- 刷新策略（对齐官方 CLI）：
  - 阈值 `max(300s, expires_in*0.5)`（默认 900 秒有效期对应 450 秒阈值），请求前检查自动刷新（token 未过期时零网络、零 DB 快路径）+ 主节点后台每分钟巡检兜底；
  - 同 `(oauth_host, refresh_token)` 通过 singleflight 合并并发刷新，并在事务中原子更新所有持有旧 `refresh_token` 的同区域 Kimi Code 渠道，成功后刷新内存渠道缓存；
  - 网络错误、`429`、`5xx` 最多重试 3 次（退避 1s、2s）；临时失败时若旧 `access_token` 未过期（留 30s 余量）回退旧 token 继续本次请求；
  - `401/403/invalid_grant` 先复查 DB 是否已被并发轮换（仅复查当前渠道自身），确认未轮换后将仍持有该旧 `refresh_token` 的同组渠道标记 `auth_required=true` 并停止后续刷新；重新 OAuth 登录后自动恢复。

## 套餐用量查询与限流冷却

- 管理接口 `GET /api/channel/:id/kimi/coding_plan/usage` 同时支持 `Kimi Code`（type 83，OAuth 自动续期后查询）与存量 `Moonshot`（type 25，`kimi-coding-plan` 或 `/coding` 地址，`sk-` 密钥查询）。
- 返回只包含白名单结构化字段（不返回原始上游响应，不含 `userId`、钱包 ID 等账号标识）：
  - `usages`：按官方 2.11.0 结构读取 `limit_5h`、`limit_7d`（仅上游返回时存在）、`limit_month_total`（`used_ratio` + `reset_time`，并附带 `kimi_ratio` / `code_ratio` 占比拆分，`kimi_ratio` 为 `0` 也会返回）；不再把旧 `usage` 周窗口误标为 5 小时额度。
  - `extra_usage`：加油包信息（兼容上游 `booster_wallet` 蛇形与 `boosterWallet` 驼峰字段）：开关状态 `enabled`、余额 `balance_cents`、累计总额 `total_cents`、月限额开关与额度、本月已用金额与币种。
- 套餐限流冷却（需开启渠道「套餐额度冷却」`plan_quota_cooldown_enabled`）：收到官方额度耗尽错误（HTTP 429 且错误码/类型含 `exceeded_current_quota_error`）时，异步查询 `/usages` 取所有已打满（`used_ratio>=1`）窗口中最晚的 `reset_time` 执行渠道冷却，避免月额度耗尽时只按 5 小时窗口冷却或永久禁用渠道。

## 与旧 Moonshot Coding Plan 渠道的关系

- 新建渠道的 Coding Plan 入口已拆分为独立的 `Kimi Code`（type 83）渠道；`Moonshot`（type 25）的 Base URL 预设下拉不再提供 `Kimi Coding Plan` 选项。
- 存量已配置的 `type=25` 且 `base_url` 为 `kimi-coding-plan` 或 `/coding` 的渠道保持可用（`sk-` 密钥推理与用量查询均保留兼容）。不带 `kimi-` 前缀的 `k3.2-flash` 等模型在这类渠道上同样纳入了 K3 参数清洗（采样参数去冲突、`max_tokens` 转 `max_completion_tokens`、`reasoning_effort` 档位归一化）。
