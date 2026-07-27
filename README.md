# Boss 直聘半自动投递助手

Chrome 扩展 + 本机轻后端 + Web 控制台，帮助用户在 Boss 直聘上按简历与筛选条件匹配岗位，并在**用户确认后**执行开聊与模板打招呼。

## 半自动确认原则

- 扩展只采集岗位与执行已确认队列，**不会**对未确认岗位自动投递。
- 匹配结果进入「待确认」后，须在 Web 控制台勾选并确认，扩展才会执行开聊与模板招呼。
- 出现验证码、频控或登录异常时熔断，已确认队列保留，等待人工处理后继续。
- 后端默认监听 `127.0.0.1:8787`，**不存储** Boss 账号密码；扩展复用浏览器中已登录的 Boss 会话。

---

## 1. 启动本机后端

```bash
go run ./cmd/server
```

可选环境变量：

| 变量 | 说明 |
|------|------|
| `AIJIANLI_LLM_API_KEY` | OpenAI 兼容 API Key；未设置时使用静态摘要 + 固定 80 分占位评分 |
| `AIJIANLI_LLM_BASE` | API Base URL（默认 `https://api.openai.com/v1`） |
| `AIJIANLI_LLM_MODEL` | 模型名（默认 `gpt-4o-mini`） |
| `AIJIANLI_LLM_FAKE=1` | 强制使用占位 Ranker（固定 80 分），即使已配置 Key；供本地 smoke / 无 Key 测试 |

健康检查：

```bash
curl -s http://127.0.0.1:8787/healthz
# 期望: ok
```

无 Key 烟雾测试（另开终端）：

```bash
chmod +x scripts/smoke_api.sh
AIJIANLI_LLM_FAKE=1 go run ./cmd/server &
./scripts/smoke_api.sh
# 期望最后一行: SMOKE OK
```

数据持久化在 `data/app.db`（SQLite）。

---

## 2. Web 控制台：简历与筛选条件

浏览器打开 [http://127.0.0.1:8787/settings.html](http://127.0.0.1:8787/settings.html)：

1. **上传简历** — 支持 PDF / docx / 纯文本；可选手填结构化摘要 JSON 兜底。
2. **筛选条件** — 城市、薪资区间、关键词、排除词/公司、最低匹配分、每日采集/投递上限、动作间隔、去重天数。
3. **打招呼模板** — 执行开聊后自动填入并发送的一条消息。
4. 点击保存（`PUT /api/config`）。

待确认与日报：

- [http://127.0.0.1:8787/](http://127.0.0.1:8787/) — 查看 `pending_confirm` 匹配结果，勾选后「确认投递」或「忽略」。
- [http://127.0.0.1:8787/report.html](http://127.0.0.1:8787/report.html) — 当日采集、确认、已打招呼、熔断状态汇总。

---

## 3. 加载 Chrome 扩展

1. Chrome → `chrome://extensions/`
2. 开启「开发者模式」
3. 「加载已解压的扩展程序」→ 选择项目根目录下的 `extension/` 文件夹
4. 扩展默认连接 `http://127.0.0.1:8787`；popup 显示「后端在线」即连通

所需权限：`zhipin.com` 页面脚本、与本机后端的 CORS 通信、`tabs`（打开岗位页执行投递）。

---

## 4. Boss 直聘：采集 → 确认 → 执行

### 4.1 登录 Boss

在 Chrome 中打开 [https://www.zhipin.com](https://www.zhipin.com) 并完成登录（扫码/密码均由 Boss 页面处理，助手不保存凭据）。

### 4.2 采集岗位

1. 打开 Boss **岗位详情页**（扩展 `manifest.json` 已匹配 `*.zhipin.com`）。
2. 点击扩展图标 → **采集本页**（单次上报当前详情）。Phase 1 **不支持**列表页连续轮询；请逐个打开详情后点采集。
3. 扩展将岗位标题、公司、城市、薪资、JD、URL 等 `POST` 到 `/api/jobs/ingest`。
4. 后端执行规则硬筛 + LLM 精排（或 `AIJIANLI_LLM_FAKE=1` 占位 80 分）→ 合格项进入 **待确认**。

### 4.3 控制台确认

1. 打开 [http://127.0.0.1:8787/](http://127.0.0.1:8787/) 刷新待确认列表。
2. 勾选要投递的岗位 → **确认投递**（`POST /api/matches/confirm`）。
3. 未确认项不会进入执行队列。

### 4.4 扩展执行开聊 + 模板招呼

1. 扩展 popup → **开始执行**（**暂停执行** 可随时停止）。
2. 后台循环：`GET /api/queue/next` → 打开岗位 URL → content script 点击「立即沟通」→ 填入模板 → 发送 → `POST /api/queue/result`。
3. 动作间隔由设置中的 `interval_min_sec` ~ `interval_max_sec` 随机等待。
4. 执行完成后在 **日报** 查看 `greeted` 计数；已沟通过的岗位回报 `already_chat` 记为 **跳过**。

---

## 5. 风控、熔断与恢复

扩展或后端在以下情况会 **打开熔断**（`POST /api/circuit/open` 或执行结果风险码）：

| 原因码 | 典型场景 |
|--------|----------|
| `captcha` | 出现验证码 / 滑块 |
| `rate_limit` | 操作过于频繁 |
| `login_required` | 会话失效，需重新登录 Boss |
| `selector_missing` | Boss 页面 DOM 改版，选择器未命中 |

熔断期间：

- `GET /api/queue/next` 返回 **423**，扩展停止拉取新任务。
- 当前执行中的匹配若回报风险错误，状态回退为 **已确认**，**不丢失队列**。
- 日报 `circuit_open=true`。

**人工处理后恢复：**

1. 在 Boss 页面完成验证 / 重新登录 / 确认页面正常。
2. 控制台或 API 解除熔断：`POST /api/circuit/close`（Web 日报页亦可操作）。
3. 若任务卡在 **执行中**，日报页点 **重置执行中**（`POST /api/queue/reset-executing`）将 `executing` → `confirmed`。
4. 扩展 popup 再次 **开始执行**，从已确认队列继续。

`GET /api/queue/next` 在今日已打招呼数 ≥ `daily_apply_max` 时返回 **429**（`code=apply_limit`）。`burst_limit` 由扩展间隔睡眠间接遵守，next 响应中亦回传该字段。

查询熔断状态：`GET /api/circuit` → `{"open":true,"reason":"captcha"}`。

---

## API 速查

| 方法 | 路径 | 用途 |
|------|------|------|
| GET | `/healthz` | 健康检查 |
| GET/PUT | `/api/config` | 筛选与执行配置 |
| POST | `/api/profile/upload` | 上传简历 |
| GET | `/api/profile` | 当前简历摘要 |
| POST | `/api/jobs/ingest` | 扩展上报岗位 |
| GET | `/api/matches?status=` | 按状态列出匹配 |
| POST | `/api/matches/confirm` | 确认投递 |
| POST | `/api/matches/skip` | 忽略 |
| GET | `/api/queue/next` | 取下一条已确认任务（达日上限则 429） |
| POST | `/api/queue/result` | 回报执行结果 |
| POST | `/api/queue/reset-executing` | 卡住的 executing → confirmed |
| GET | `/api/circuit` | 熔断状态 |
| POST | `/api/circuit/open` | 打开熔断 |
| POST | `/api/circuit/close` | 关闭熔断 |
| GET | `/api/report/today` | 当日日报 |

完整闭环可用 `scripts/smoke_api.sh` 在无 Boss 浏览器环境下验证。
