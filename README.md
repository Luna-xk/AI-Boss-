# AI简历 · Boss 半自动助手

本机 **Chrome 侧边栏扩展** + **Go 后端（SQLite）**，在 Boss 直聘搜索页采集岗位，按简历与筛选条件打分，**由你勾选确认后再打招呼**。

> 半自动、不存 Boss 密码、默认只监听 `127.0.0.1`。请勿用于违规批量骚扰；注意平台风控与个人账号安全。

---

## 界面一览

左侧为 Boss 搜索页，右侧为扩展侧边栏（岗位 / 设置 / 日报）：

![Boss 搜索页与侧边栏并排](docs/images/boss-search-and-sidepanel.png)

待确认列表示例（含匹配分与理由）：

![侧边栏岗位列表](docs/images/sidepanel-jobs.png)

侧边栏「岗位」页可批量采集、查看匹配分与理由，勾选后打招呼：

| 区域 | 说明 |
|------|------|
| 顶部状态 | 「后端在线」表示本机服务可用；熔断触发时需人工处理后再继续 |
| 采集列表 | 抓取当前搜索列表可见岗位并上报后端筛选 |
| 采集当前 | 采集右侧详情/当前选中岗位（JD 更全） |
| 待确认列表 | 仅展示通过规则且分数达标的岗位；含匹配分、公司、城市、理由 |
| 打招呼 | 对勾选岗位确认并执行「立即沟通 + 模板消息」 |

---

## 快速开始

### 1. 启动本机后端

需要 Go 1.25+（见 `go.mod`）。

```bash
cd aijianli
go run ./cmd/server
```

终端出现 `listening on 127.0.0.1:8787` 即成功。数据文件：`data/app.db`（已在 `.gitignore`，不会进仓库）。

健康检查：

```bash
curl -s http://127.0.0.1:8787/healthz
# 期望: ok
```

可选环境变量：

| 变量 | 说明 |
|------|------|
| `AIJIANLI_LLM_API_KEY` | OpenAI 兼容 API Key；**未设置**时用启发式评分（按设置关键词 + 简历摘要） |
| `AIJIANLI_LLM_BASE` | API Base（默认 `https://api.openai.com/v1`） |
| `AIJIANLI_LLM_MODEL` | 模型名（默认 `gpt-4o-mini`） |
| `AIJIANLI_LLM_FAKE=1` | 强制固定 80 分，便于本地联调 / smoke |

无浏览器烟雾测试：

```bash
chmod +x scripts/smoke_api.sh
AIJIANLI_LLM_FAKE=1 go run ./cmd/server &
./scripts/smoke_api.sh
# 期望最后一行: SMOKE OK
```

### 2. 加载 Chrome 扩展

1. 打开 `chrome://extensions/`，打开「开发者模式」
2. 「加载已解压的扩展程序」→ 选择仓库中的 `extension/`（当前版本见 `extension/manifest.json`）
3. 点击工具栏图标，打开 **侧边栏**
4. 确认顶部显示 **后端在线**

代码更新后：在扩展页点「重新加载」，必要时刷新 Boss 页面。

### 3. 上传简历（首次）

侧边栏暂不支持上传文件，请用本机设置页：

[http://127.0.0.1:8787/settings.html](http://127.0.0.1:8787/settings.html)

上传 PDF/文本简历后，后端会生成摘要，供匹配打分使用。城市、薪资、关键词、打招呼模板也可在侧边栏「设置」修改；保存后会按新规则重筛（含此前被跳过的岗位）。

---

## 日常使用流程

1. 保持 `go run ./cmd/server` 运行，侧边栏显示「后端在线」
2. Chrome 登录 [Boss 直聘](https://www.zhipin.com)，进入**职位搜索列表**并滚动加载
3. 侧边栏点 **采集列表**（或点开某个岗后用 **采集当前**）
4. 在「岗位」页查看待确认列表 → 勾选 → **打招呼**
5. 执行中可随时 **暂停执行**；遇验证码/频控时点 **解除熔断**，处理完 Boss 页面后再继续

### 采集结果怎么读

- 提示类似 `采集 30/30：待确认 N，跳过 M`：M 表示未过规则、分数不够或短期内已处理过
- **列表只显示「待确认」**；跳过项不在侧边栏展示
- 若 N 长期为 0：检查侧边栏「设置」里的城市 / 薪资 / 关键词 / 最低分；改完保存会自动重筛
- 「日采集上限」默认较高时可在设置中调整；触达上限后需提高上限或次日再采

### 筛选逻辑（简要）

1. **硬规则**：城市（含「全国」、允许远程）、薪资区间、关键词（含 golang↔go、区块链↔web3 等扩展）、排除词、时薪岗位等  
2. **打分**：有 LLM Key 时精排；否则启发式评分；低于「最低分」进入跳过  
3. **去重**：同一岗位在去重天数内不会重复进入待确认；改设置后可重筛复活

---

## 目录结构

```
aijianli/
├── cmd/server/          # 本机 HTTP 服务入口
├── internal/            # API / 匹配 / 存储 / 熔断 / 简历
├── extension/           # Chrome MV3 侧边栏扩展
├── web/                 # 可选 Web 控制台（设置、日报）
├── scripts/smoke_api.sh # API 烟雾测试
├── docs/images/         # 说明截图
└── data/                # 本地 SQLite（不入库）
```

---

## 风控与熔断

出现验证码、操作过频、需重新登录或页面选择器失效时会打开熔断：

| 原因码 | 场景 |
|--------|------|
| `captcha` | 验证码 / 滑块 |
| `rate_limit` | 操作过于频繁 |
| `login_required` | Boss 会话失效 |
| `selector_missing` | 页面改版导致解析失败 |

熔断期间不再拉取新的打招呼任务；已确认队列保留。人工在 Boss 页处理完成后，侧边栏点 **解除熔断**，再继续打招呼。今日打招呼数达到 `daily_apply_max` 时暂停至次日。

---

## Web 控制台（可选）

| 页面 | 地址 |
|------|------|
| 设置 / 上传简历 | http://127.0.0.1:8787/settings.html |
| 日报 | http://127.0.0.1:8787/report.html |

日常推荐只用侧边栏；上传简历仍走设置页。

---

## API 速查

| 方法 | 路径 | 用途 |
|------|------|------|
| GET | `/healthz` | 健康检查 |
| GET/PUT | `/api/config` | 筛选与执行配置 |
| POST | `/api/profile/upload` | 上传简历 |
| GET | `/api/profile` | 简历摘要 |
| POST | `/api/jobs/ingest` | 单条上报 |
| POST | `/api/jobs/ingest-batch` | 批量上报 |
| GET | `/api/matches?status=` | 按状态列出 |
| POST | `/api/matches/confirm` | 确认打招呼 |
| POST | `/api/matches/skip` | 忽略 |
| POST | `/api/matches/refilter` | 按当前设置重筛 |
| GET | `/api/queue/next` | 取下一条已确认任务 |
| POST | `/api/queue/result` | 回报执行结果 |
| GET/POST | `/api/circuit`、`/open`、`/close` | 熔断 |
| GET | `/api/report/today` | 当日日报 |

设计与实现计划见 `docs/superpowers/`。

---

## 许可与免责

本项目仅供个人学习与求职效率辅助。使用时请遵守 Boss 直聘用户协议与当地法律法规；因滥用导致的账号限制由使用者自行承担。
