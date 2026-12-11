# 用户画像（User Portrait）

## 使用方式

从管理后台的用户菜单进入「用户画像」，或从用户列表的行操作打开某个用户。首页可搜索用户，也可从近 7 天净消耗排行和当前浏览器的最近查看记录中选择。页面顶部的余额与档案反映当前账户状态，时间选择只作用于下方用量分析。

- 支持今天、近 24 小时、昨天、近 7 天、本周、近 30 天、本月、上月和自定义时间。自定义时间最多 366 天。URL 保留用户 ID、日期预设、粒度、所选模型及自定义区间的起止时间，日历预设在打开时按浏览器时区计算。
- 趋势图可切换额度、Token、请求数、模型堆叠、输入输出拆分和上一周期对比。环形图与模型表可聚焦单个模型。调用流向图包含令牌、计费分组、模型和上游渠道，时段图按区间长度展示 24 小时分布或一周热力图。
- 模型表支持搜索、排序、列显示和 CSV 导出。「查看日志」按用户 ID、精确模型名和请求时间打开日志，所以更改过用户名的用户仍可查看留存的旧日志。
- 钱包、有效订阅和可用签到额度构成余额概览。邀请奖励单列，转入钱包后可消费。无限量订阅显示为无限，续航由近 7 天日均净消耗估算，实际扣费遵循账户与订阅的扣款规则。

页面复用 `UserSelector`、`DateTimePicker`、`UserQuotaDialog`、`SectionPageLayout` 和共享数据表。桑基图沿用现有看板的流向构建逻辑。画像图表另有按用户与模型联动、输入输出拆分和上一周期叠加的需求，由本页的 VChart 规格处理。 [前端实现](../web/src/features/user-portrait)

## 接口与权限

| 请求 | 返回内容 |
| --- | --- |
| `GET /api/user/portrait/candidates?days=7&limit=12` | 按净额度排序的用户 ID、用户名、显示名和钱包余额 |
| `GET /api/user/:id/portrait/summary` | 用户档案和余额快照 |
| `GET /api/user/:id/portrait/analytics` | 区间指标、时间序列、模型和令牌汇总、调用流向、热力图 |

接口走现有后台身份验证和 Casbin 的 `user_portrait:read`。内置管理员默认获得读取权限，具有系统管理员身份且仍有权限时才显示入口。超级管理员可查看流向中的节点名。接口禁止 HTTP 缓存，邮件只显示掩码，账户绑定只返回类型。调额沿用用户管理的权限及身份验证流程。相关控制参照 OWASP ASVS 5.0.0 的 8.1.1、8.1.2、8.2.1–8.2.3 和 8.3.1。 [权限定义](../service/authz/resources_user_portrait.go) · [OWASP ASVS](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x17-V8-Authorization.md)

`analytics` 接收秒级 `start_timestamp`、`end_timestamp`、IANA `tz` 和 `granularity`（`hour`、`day`、`week`、`month`）。区间左闭右开。可用 `compare=false` 关闭对比，或传入 `prev_start_timestamp` 和 `prev_end_timestamp`。UTC 小时是历史数据的最小单位，非整点的边界会纳入对应整小时桶。相邻对比区间共享的边界小时归入当前区间。返回的 `meta` 包含生效区间、时间轴和精度提示。非整小时时差的时区按 UTC 桶起点换算，也标为近似。日志联动使用界面所选时间，逐条日志以实际时间过滤。 [控制器](../controller/user_portrait.go) · [聚合](../model/user_portrait_usage.go)

`quota` 是退款后的净用量，`gross_quota` 是退款前用量，`refund_quota` 是已退额度。金额占比与桑基图按退款前的非负用量计算。旧记录只有 Token 总数时，差值在 `unsplit_tokens` 中呈现。任务只有真实 Token 用量时才加入 Token 拆分，视频秒数、图片张数和厂商计费积分维持原有计费单位。扣费来源读取结算账本，观察期、待结算记录或金额对账存在缺口时标为部分覆盖。 [统计写入](../model/log.go) · [任务用量](../service/task_billing.go)

## 数据留存与上线

- 新用量与历史小时记录都存于主库 `quota_data`。按 `user_id, created_at` 查询，原始日志清理后仍可查已持久化的用量。升级前关闭统计或已清理的历史记录受当时采集范围限制，历史数据无需重写。
- 请求先累积在当前节点内存，批量写入小时快照。快照具有唯一桶 ID，写入异常可按同一 ID 重试。查询会以当前节点的未刷盘数据补齐最新用量，其他节点的增量在刷盘后可见。正常退出会尝试最后一次刷盘，强制终止或主库持续故障时，尚未写入的增量可能丢失。
- 数据看板或详细日志开关关闭时，画像仍会采集。升级后的上游渠道测试流量留在现有看板与日志的统计路径中。旧记录缺少测试来源的标识时按历史存量口径展示。
- 升级多节点部署时先停止旧版本写入，让旧进程完成退出刷盘，再启动新版本节点。这样旧版按维度更新小时桶的逻辑与新版快照不会写到同一条记录。 [持久化实现](../model/usedata.go)

## 验证方式

后端集成测试使用真实路由、后台会话和 Casbin，覆盖普通用户及未登录拦截、权限撤销、会话失效、字段脱敏、改名前日志的精确筛选、夏令时、历史 Token、退款与余额口径。用专用测试库设置 `PORTRAIT_TEST_MYSQL_DSN`、`PORTRAIT_TEST_POSTGRES_DSN` 和 `PORTRAIT_TEST_CLICKHOUSE_DSN` 可同时运行 MySQL、PostgreSQL 和独立 ClickHouse 日志库用例。 [集成测试](../router/user_portrait_test.go)

```sh
GOMAXPROCS=2 go test -p 1 ./router -run 'Test(UserPortraitAPI|AccessTokenCatalog)' -count=1 -v
GOMAXPROCS=2 go test -p 1 ./model ./relay/channel/task/jsplugin ./service ./controller \
  -run 'Test(GetFlowQuotaData|LogQuotaData|PortraitUsage|LogStatsDatabaseMatrix|TaskAdaptor|RefundTaskQuota|RunTaskPollingOnce|ManageUserQuotaRecordsTopupAndAudit)' -count=1
GOMAXPROCS=2 go test -p 1 ./router -run '^TestAccessTokenRouteRulesCoverEveryDashboardRoute$' -count=1
GOMAXPROCS=2 go build -p 1 -o "$verify_dir/new-api-portrait" .
```

前端命令在 `web/` 下执行。先构建前端资源，再构建嵌入该资源的 Go 服务，所有资源密集型检查串行运行。

```sh
bun run i18n:sync
bun run build:check
bun run test --maxWorkers=1 src/features/user-portrait src/features/usage-logs/__tests__/api.test.ts \
  src/hooks/__tests__/sidebar-config.test.tsx src/features/users/components/__tests__/step-up-verification.test.tsx
bun run lint
```

画像接口回归在 SQLite 3.50.4、MySQL 8.4.10、PostgreSQL 16.14 及 SQLite 主库搭配 ClickHouse 25.8.33.6 日志库四种环境通过。

三个主库各验证了空库初始化和从 `v1.0.0-rc.52` 升级，两条路径均启动两次。通过 `SQLITE_PATH` 或 `SQL_DSN` 指向独立库，以 `PORT=19763 "$verify_dir/new-api-portrait" --log-dir "$verify_dir/logs"` 启动服务，检查 `GET /api/status` 返回成功后发送 `SIGTERM`。对比两次启动后 `quota_data`、`users` 的列、索引和约束，并尝试插入重复 `bucket_id`。三库均保留旧索引与约束，新增用户时间索引生效，重复桶 ID 被拒绝。旧样本保留 2 条数据、65 额度、170 Token、12 缓存读取 Token 和 14 缓存创建 Token。

Go 服务构建、定向后端回归、前端类型检查和生产构建均通过。前端共 42 项相关单测通过，七个语言环境均包含本次新增的 66 项翻译。用 Chromium 147.0.7727.15 访问嵌入生产资源的 Go 服务，验证了管理员入口和候选用户、四种图表、预设切换、自定义区间、CSV、模型联动及旧用户名日志下钻。普通用户登录后看不到菜单，直连跳转 403。

本次涉及的 TypeScript 文件通过 lint。全仓 `bun run lint` 仍报告社区看板 `studio.tsx` 第 40 行的既有花括号错误。`TestAccessTokenRouteRulesCoverEveryDashboardRoute` 仍报告社区、内容审计豁免及前端版本发布等 16 条既有路由缺少令牌范围声明，新增画像路由通过权限与范围声明检查。

<details>
<summary>原方案与图表设计示例</summary>

# 前后端落地方案（设计阶段）

本文档定义管理后台「用户画像」功能的完整技术架构、数据持久化与更新机制、API 契约、前端交互布局以及核心图表（`@visactor/react-vchart`）实现规范，供前后端研发直接对照落地。

---

## 一、功能定位与权限边界（仅管理员可见）

### 1.1 核心目标

面向管理员（`Admin` / `Root`）提供单用户全景分析工作台，支持检索并随时切换**任意用户**，一站式查看：

- **实时账户资产与余额续航**：总可用额度及资金池拆解（钱包永久额度、生效中订阅额度、签到/限时赠送额度、邀请奖励额度）、历史累计消耗、近 7 日日均消耗速率与预计可用天数预警；
- **多时间维度用量统计**：支持 **今天、近 24 小时、昨天、近 7 天、本周、近 30 天、本月、上月、自定义起止时间** 查询，支持按 **小时 / 天 / 周 / 月** 切换趋势粒度及上一周期环比对比；
- **模型级精细拆解**：查看使用了哪些模型、各模型调用次数、输入 Token（`prompt_tokens`）、输出 Token（`completion_tokens`）、总 Token、消耗额度及占比；
- **调用链路与行为特征**：该用户旗下各 API 令牌（Token）消耗排行、计费分组与上游渠道流向（桑基图）、7×24 小时调用活跃时段热力分布，以及一键下钻至原始调用日志。

### 1.2 严格的权限与安全边界（普通用户完全不可见）

普通终端用户（`role == 1`，`common.RoleCommonUser`）**完全不可见、不可访问**该功能，必须在前后端同时实施强制隔离：

| 层级 | 强制控制措施 |
| --- | --- |
| **后端路由鉴权** | 所有画像接口必须挂载在 `router/api-router.go` 的 `adminRoute`（使用 `middleware.AdminAuth()` + `middleware.DisableCache()`），`role < common.RoleAdminUser (10)` 直接拦截返回 `403` |
| **细粒度 RBAC 权限** | 在 `service/authz/` 注册资源权限（或纳入用户管理/运营分析权限矩阵），默认仅授予内置 `admin` 与 `root` 角色；绝不向普通用户开放 `/self` 变体接口 |
| **管理员分级脱敏** | 参照 `model/usedata_flow.go` 现有约定：`Admin (role = 10)` 可查看 `channel_id` / `channel_name`，但隐藏集群内部 `node_name`；仅 `Root (role = 100)` 返回 `node_name` |
| **敏感凭据零暴露** | 画像接口严禁返回 `password`、`access_token`、TOTP 密钥、Passkey 凭据或完整第三方 OAuth 令牌；`user_id <= 0` 或目标用户不存在时返回明确错误码 |
| **前端路由与菜单守卫** | 路由 `beforeLoad` 校验 `auth.user.role >= ROLE.ADMIN`，否则 `redirect({ to: \x27/403\x27 })`；侧边栏注册表 `sidebar-registry.ts` 设置 `requiredRole: ROLE.ADMIN`，普通用户在侧边栏、全局搜索（`CommandMenu`）及直连 URL 下均无任何入口 |

---

## 二、数据存储、实时更新与持久化方案

### 2.1 现有存储痛点与选型结论

1. **为什么不能只查日志表 `LOG_DB.logs`？**
   - 生产环境普遍启用日志定期清理（`DatabaseCleanupRequestLogs`），清理后无法统计历史月度/季度画像；
   - 高频用户百万级日志实时 `GROUP BY model_name` 在 MySQL / SQLite 下会产生严重慢查询。
2. **现有主库聚合表 `DB.quota_data` 的四个待补齐缺口：**
   - **刷盘延迟与重启丢数**：`LogQuotaData` 先写内存 `CacheQuotaData`，每隔 `DataExportInterval` 分钟才落库，未刷盘前查“今天 / 近 24 小时”缺少最新几分钟数据，且进程退出未强制刷盘；
   - **缺少输入/输出 Token 字段**：仅有总 `token_used`，未拆分 `prompt_tokens` 与 `completion_tokens`；
   - **任务计费与退款未闭环**：`RecordTaskBillingLog` 未写入 `TokenUsed`，且 `LogTypeRefund`（退款）未冲减 `quota_data`；
   - **缺少单用户时间范围联合索引**：按 `user_id + created_at` 范围扫描未命中最佳复合索引。

**最终架构选型：「主库小时级预聚合表 (`quota_data`) 平滑升级 + 进程内存按用户分桶实时合并 + 实时资产表点查」**

```text
[Relay 扣费 / 异步任务扣费 / 失败退款]
   ├── 写 LOG_DB.logs（保留单次请求明细，供穿透排查）
   └── 写内存双层缓存 CacheQuotaData[userID][bucketKey]（时间戳按 3600s 整点小时对齐）
           │
           ├── 定时任务 (DataExportInterval) + Graceful Shutdown 退出钩子 ──> 批量事务落盘 DB.quota_data
           │
[管理员查询用户画像]
   ├── 1. 实时资产快照：点查主库 users + user_subscriptions + checkin_accounts（毫秒级）
   ├── 2. 历史聚合数据：扫描主库 quota_data（命中 idx_qdt_user_created 联合索引）
   ├── 3. 未落盘实时增量：RLock 读取内存 CacheQuotaData[userID] 并在 Go 内存与 (2) 合并（0 延迟）
   └── 4. 扣费资金来源拆解：点查主库 checkin_usages（复用 model/user_activity.go 口径）
```

### 2.2 数据库表结构与索引升级（三库兼容）

在 `model/usedata.go` 的 `QuotaData` 结构体上扩展以下字段与索引（保持向后兼容，不破坏现有 `/api/data/*` 与 `/api/rankings`）：

```go
type QuotaData struct {
	Id               int    `json:"id"`
	UserID           int    `json:"user_id" gorm:"index;index:idx_qdt_user_created,priority:1"`
	Username         string `json:"username" gorm:"index:idx_qdt_model_user_name,priority:2;size:64;default:\x27\x27"`
	ModelName        string `json:"model_name" gorm:"index:idx_qdt_model_user_name,priority:1;size:64;default:\x27\x27"`
	CreatedAt        int64  `json:"created_at" gorm:"bigint;index:idx_qdt_created_at,priority:2;index:idx_qdt_user_created,priority:2"`
	UseGroup         string `json:"use_group" gorm:"index;size:64;default:\x27\x27"`
	TokenID          int    `json:"token_id" gorm:"index;default:0"`
	ChannelID        int    `json:"channel_id" gorm:"index;default:0"`
	NodeName         string `json:"node_name" gorm:"index;size:64;default:\x27\x27"`
	PromptTokens     int64  `json:"prompt_tokens" gorm:"bigint;default:0"`
	CompletionTokens int64  `json:"completion_tokens" gorm:"bigint;default:0"`
	TokenUsed        int    `json:"token_used" gorm:"default:0"`
	Count            int    `json:"count" gorm:"default:0"`
	Quota            int    `json:"quota" gorm:"default:0"`
}
```

**跨数据库兼容硬性要求（SQLite / MySQL >= 5.7.8 / PostgreSQL >= 9.6）：**
- 仅通过新增列（GORM `AutoMigrate` 自动生成 `ALTER TABLE quota_data ADD COLUMN ...`）与新增索引升级，**严禁**执行 SQLite 不支持的 `ALTER COLUMN`；
- 聚合查询接收结果的 Go DTO 中，`Count`、`Quota`、`TokenUsed`、`PromptTokens`、`CompletionTokens` 全部定义为 `int64`，避免重度用户长周期 `SUM(...)` 溢出；
- 历史存量记录的 `prompt_tokens` 与 `completion_tokens` 为 `0`，当 `prompt_tokens + completion_tokens == 0 && token_used > 0` 时，接口与前端将其归入 `unsplit_tokens`（历史未拆分 Token），保证总 Token 严丝合缝。

### 2.3 内存缓存结构改造、批量持久化与防丢数

1. **双层内存索引（O(1) 写入 + 单用户微秒级读取）**：
   - 定义可比较结构体 `quotaBucketKey`（包含 `UserID, ModelName, CreatedAt, UseGroup, TokenID, ChannelID, NodeName`）；
   - 将全局扁平 map 改为 `map[int]map[quotaBucketKey]*QuotaData`（外层 key 为 `UserID`），锁升级为 `sync.RWMutex`；
   - **查询合并函数 `ReadPendingQuotaDataByUser(userID int, start, end int64)`**：加读锁 `RLock()`，仅拷贝该 `userID` 下 `CreatedAt in [start, end]` 的切片副本（通常 `< 20` 条），毫秒内释放读锁，与 DB 查询结果在内存合并。
2. **原子交换与批量刷盘**：
   - `SaveQuotaDataCache()` 加写锁后立刻创建一个新空 map 将旧 map 替换出来并释放锁（不阻塞线上 Relay 请求写入），随后在后台按每批 100~200 条执行事务合并写入。
3. **优雅退出强制落盘**：
   - 在服务退出信号处理流程（Graceful Shutdown）中显式调用一次 `model.SaveQuotaDataCache()`，彻底消除发版重启丢失最近几分钟统计的问题。
4. **计费与退款对账闭环**：
   - `model/log.go` 的 `RecordConsumeLog`：写入 `PromptTokens` 与 `CompletionTokens`；
   - `model/log.go` 的 `RecordTaskBillingLog`：补传任务 Token（若有）及消耗额度；
   - 退款日志（`LogTypeRefund`）：向对应整点小时桶写入负向 `Quota`（`Count` 不累加），确保画像净消耗与用户实际扣费一致。
5. **可选后台回填任务**：
   - 基于 `model/system_task.go` 提供管理员手动触发的一次性幂等回填任务，按 `id` 游标分批读取仍在留存期内的 `LOG_DB.logs`（`type = LogTypeConsume`），补齐近期历史数据的输入/输出 Token 拆分。

---

## 三、时间维度与后端 API 契约

### 3.1 全时间维度与跨时区桶聚合算法

- `quota_data.created_at` 固定为 **UTC 秒级整点小时时间戳**（`ts - ts % 3600`），最小粒度为 **1 小时**。
- 前端请求携带：
  - `start_timestamp` / `end_timestamp`（秒级时间戳，前端根据当前预设与本地时区计算）
  - `tz`（IANA 时区字符串，如 `Asia/Shanghai`、`America/New_York`，非法或为空时回退 `UTC`）
  - `granularity`（`hour` | `day` | `week` | `month`）
  - `compare`（`true` | `false`，是否同时返回上一环比周期聚合指标）
- **跨库无方言时区聚合策略**：
  - 不在 SQL 中使用方言差异巨大的 `DATE_FORMAT` / `DATE_TRUNC`；
  - 单用户单次查询（上限 `366 天`）在 SQL 层仅按 `idx_qdt_user_created` 扫描小时桶：
    ```sql
    SELECT model_name, created_at, use_group, token_id, channel_id, node_name,
           COALESCE(SUM(count), 0) AS count,
           COALESCE(SUM(quota), 0) AS quota,
           COALESCE(SUM(token_used), 0) AS token_used,
           COALESCE(SUM(prompt_tokens), 0) AS prompt_tokens,
           COALESCE(SUM(completion_tokens), 0) AS completion_tokens
    FROM quota_data
    WHERE user_id = ? AND created_at >= ? AND created_at <= ?
    GROUP BY model_name, created_at, use_group, token_id, channel_id, node_name
    ```
  - 取出小时级结果并合并内存 `CacheQuotaData[userID]` 后，在 Go 层使用 `time.Unix(row.CreatedAt, 0).In(loc)` 按 `hour / day / week (周一0点) / month (月初0点)` 归并时间桶并生成连续时间轴 `buckets`，**100% 跨库一致且支持任意时区**。

| 预设枚举 (`preset`) | 时间范围定义（按管理员浏览器时区 `tz`） | 默认 `granularity` | 环比上一周期 (`prev_range`) |
| --- | --- | --- | --- |
| `today`（今天） | 今日 `00:00:00` ~ 当前时刻 `now` | `hour` | 昨日 `00:00:00` ~ 昨日同分秒（等长对齐） |
| `24h`（近 24 小时） | `(now - 23h) 整点` ~ `now`（共 24 个整点小时桶） | `hour` | 前一个 24 小时区间 |
| `yesterday`（昨天） | 昨日 `00:00:00` ~ 昨日 `23:59:59` | `hour` | 前日 `00:00:00` ~ 前日 `23:59:59` |
| `7d`（近 7 天，默认） | `今日0点 - 6天` ~ `now` | `day` | 前 7 天 |
| `this_week`（本周） | 本周一 `00:00:00` ~ `now` | `day` | 上周一 `00:00:00` ~ 上周同时刻 |
| `30d`（近 30 天） | `今日0点 - 29天` ~ `now` | `day` | 前 30 天 |
| `this_month`（本月） | 本月 1 日 `00:00:00` ~ `now` | `day` | 上月 1 日 `00:00:00` ~ 上月同日同时刻 |
| `last_month`（上月） | 上月 1 日 `00:00:00` ~ 上月末 `23:59:59` | `day` | 上上月全月 |
| `custom`（自定义） | 自定义 `start` ~ `end`（最大跨度 `<= 366 天`） | `<=48h` 为 `hour`；`<=90d` 为 `day`；`>90d` 为 `week`（支持手动切换） | `[start - (end - start), start - 1]` |

### 3.2 接口设计（挂载于 `/api/user`，仅 `AdminAuth`）

拆分为 **3 个只读接口**（切换时间段时仅重拉 `analytics`，顶部用户档案与实时余额卡片不闪烁、不重复查库）：

#### 1. 画像候选用户名片列表（未选用户时的引导页）
- **请求**：`GET /api/user/portrait/candidates?days=7&limit=12`
- **逻辑**：聚合近 `days` 天消耗最高的 Top N 活跃用户，关联 `users` 表基础信息与当前总可用余额，供管理员一键点选进入画像。

#### 2. 单用户身份档案与实时资产快照
- **请求**：`GET /api/user/:id/portrait/summary`
- **响应结构**：
```json
{
  "success": true,
  "message": "",
  "data": {
    "user": {
      "id": 1024,
      "username": "alice",
      "display_name": "Alice Chen",
      "role": 1,
      "status": 1,
      "group": "vip",
      "email": "alice@example.com",
      "remark": "核心企业客户",
      "created_at": 1730000000,
      "last_login_at": 1765350000,
      "last_active_at": 1765382100,
      "bindings": ["email", "github", "2fa", "passkey"]
    },
    "balance": {
      "total_available_quota": 18500000,
      "wallet_quota": 12000000,
      "subscription_quota": 5000000,
      "active_subscriptions": 1,
      "subscription_nearest_expire_at": 1767225600,
      "checkin_quota": 1500000,
      "checkin_nearest_expire_at": 1765468800,
      "aff_quota": 300000,
      "lifetime_used_quota": 96400000,
      "lifetime_request_count": 48210,
      "avg_daily_quota_7d": 1850000,
      "estimated_runway_days": 10.0
    }
  }
}
```

#### 3. 单用户区间用量与图表多维聚合
- **请求**：`GET /api/user/:id/portrait/analytics?start_timestamp=1764777600&end_timestamp=1765382400&granularity=day&tz=Asia/Shanghai&compare=true`
- **响应结构**：
```json
{
  "success": true,
  "message": "",
  "data": {
    "meta": {
      "start_timestamp": 1764777600,
      "end_timestamp": 1765382400,
      "prev_start_timestamp": 1764172800,
      "prev_end_timestamp": 1764777599,
      "granularity": "day",
      "timezone": "Asia/Shanghai",
      "buckets": [1764777600, 1764864000, 1764950400, 1765036800, 1765123200, 1765209600, 1765296000]
    },
    "kpis": {
      "quota": 12950000,
      "prev_quota": 10200000,
      "total_tokens": 38420100,
      "prev_total_tokens": 31050000,
      "prompt_tokens": 29800000,
      "completion_tokens": 8620100,
      "unsplit_tokens": 0,
      "request_count": 6420,
      "prev_request_count": 5890,
      "distinct_models": 7,
      "active_buckets": 7,
      "total_buckets": 7,
      "funding_source": {
        "wallet_quota": 8450000,
        "subscription_quota": 3500000,
        "checkin_quota": 1000000,
        "history_complete": true
      }
    },
    "tags": ["high_frequency", "model_concentrated", "long_context"],
    "series_by_model": [
      {
        "bucket": 1764777600,
        "model_name": "claude-3-7-sonnet-20250219",
        "quota": 1520000,
        "token_used": 4050000,
        "prompt_tokens": 3200000,
        "completion_tokens": 850000,
        "count": 610
      }
    ],
    "prev_totals_by_bucket": [
      { "bucket_index": 0, "quota": 1100000, "token_used": 3100000, "count": 520 }
    ],
    "models": [
      {
        "model_name": "claude-3-7-sonnet-20250219",
        "count": 3890,
        "prompt_tokens": 19500000,
        "completion_tokens": 5200000,
        "token_used": 24700000,
        "quota": 8300000,
        "quota_share": 0.6409,
        "token_share": 0.6429,
        "last_used_at": 1765380800
      }
    ],
    "tokens_breakdown": [
      {
        "token_id": 88,
        "token_name": "Cursor-主力Key",
        "count": 5100,
        "token_used": 31200000,
        "quota": 10800000,
        "quota_share": 0.8339
      }
    ],
    "flows": [
      {
        "node_name": "hk-node-1",
        "token_id": 88,
        "token_name": "Cursor-主力Key",
        "use_group": "vip",
        "model_name": "claude-3-7-sonnet-20250219",
        "channel_id": 12,
        "channel_name": "Anthropic-Ent-01",
        "count": 3890,
        "token_used": 24700000,
        "quota": 8300000
      }
    ],
    "weekday_hour_heatmap": [
      { "weekday": 1, "hour": 14, "count": 320, "quota": 740000, "token_used": 2150000 }
    ]
  }
}
```

---

## 四、前端页面交互与视觉布局方案

### 4.1 路由、导航与三大入口

1. **路由文件**：`web/src/routes/_authenticated/users/portrait.tsx`
   - `beforeLoad` 严格校验 `auth.user.role >= ROLE.ADMIN`，普通用户直接重定向 `/403`；
   - URL Search Schema（Zod 校验并持久化所有筛选状态，支持复制链接分享）：
     ```ts
     const portraitSearchSchema = z.object({
       userId: z.coerce.number().int().positive().optional().catch(undefined),
       preset: z
         .enum([
           'today',
           '24h',
           'yesterday',
           '7d',
           'this_week',
           '30d',
           'this_month',
           'last_month',
           'custom',
         ])
         .optional()
         .catch('7d'),
       start: z.coerce.number().int().positive().optional().catch(undefined),
       end: z.coerce.number().int().positive().optional().catch(undefined),
       granularity: z.enum(['hour', 'day', 'week', 'month']).optional().catch(undefined),
       metric: z.enum(['quota', 'tokens', 'requests']).optional().catch('quota'),
       model: z.string().optional().catch(undefined),
     })
     ```
2. **入口 1 — 侧边栏菜单**：`web/src/lib/sidebar-registry.ts` 的 `users` 项（`requiredRole: ROLE.ADMIN`）扩展 `configUrls` 与 `rootSubItems`：
   - `{ titleKey: 'User portrait', url: '/users/portrait' }`
3. **入口 2 — 用户管理表格行操作**：`web/src/features/users/components/data-table-row-actions.tsx` 增加「用户画像」操作项，点击导航至 `/users/portrait?userId=<row.id>`。
4. **入口 3 — 画像页内快捷切换**：吸顶控制栏内置 `UserSelector` 远程搜索框 + `localStorage` 最近浏览的 5 个用户快捷胶囊，无需返回用户列表即可秒切目标用户。

### 4.2 页面五层栅格布局

```text
+----------------------------------------------------------------------------------------------------+
| [Sticky 顶部控制栏]                                                                                |
|  [🔍 选择用户: Alice Chen (#1024) ▾]  最近查看: [bob #12] [team-ai #89]                            |
|  [今天][24小时][昨天][近7天●][本周][近30天][本月][上月][📅 自定义]  粒度:[时|天|周|月]  [导出][🔄] |
+----------------------------------------------------------------------------------------------------+
| [Row 1 - 左 5 列：用户身份与行为标签卡]        | [Row 1 - 右 7 列：实时余额构成与续航预警卡]       |
|  头像 · Alice Chen (#1024) [正常] [VIP 分组]   |  当前总可用余额: $37.00   [预计续航 10.0 天 · 健康]|
|  画像标签: [🔥高频主力] [🟣模型集中] [📜长输入]|  [██████████钱包 $24 | ████订阅 $10 | ██赠金 $3]  |
|  注册时间 · 最后登录 · 最后调用时间            |  钱包永久: $24.00 · 订阅剩余: $10.00 · 赠金: $3.00|
|  快捷按钮: [💰 调整额度] [📋 查看该用户日志]   |  邀请余额: $0.60  · 历史总消耗: $192.80 (48,210次)|
+------------------------------------------------+---------------------------------------------------+
| [Row 2：区间核心 KPI 五联卡（tabular-nums 等宽数字 + 环比涨跌徽章 + 微缩构成条）]                  |
|  1. 区间消耗额度 ($25.90 / ↑26.9%)    2. 区间总 Token (38.42M / 输入78% : 输出22%)                 |
|  3. 调用总次数 (6,420 / 均耗 $0.004)  4. 覆盖模型数 (7 个 / 主力模型占 64.1%)                      |
|  5. 周期活跃度与扣费来源 (7/7 活跃 · 钱包 65% / 订阅 27% / 赠金 8%)                                |
|  [条件渲染筛选条] 当点击任意模型下钻时显示: [当前聚焦模型: claude-3-7-sonnet  ✕ 清除筛选]          |
+----------------------------------------------------------------------------------------------------+
| [Row 3 - 左 8 列：时序趋势主图 (Chart 1)]           | [Row 3 - 右 4 列：模型占比环形图 (Chart 2)]  |
|  指标切换: [消耗额度●][Token][请求数]               |  维度: [按消耗额度●][按Token][按次数]        |
|  模式切换: [按模型堆叠●][输入/输出Token][环比对比]  |  中心动态指标 + 环形扇区 + Top 6 图例进度列表|
|  柱状 / 面积切换: [📊 柱状] [📈 面积]               |  (点击扇区或列表项 -> 联动过滤全页趋势图!)   |
+-----------------------------------------------------+----------------------------------------------+
| [Row 4 - 左 7 列：调用链路流向桑基图 (Chart 3)]     | [Row 4 - 右 5 列：时段活跃热力图 (Chart 4)]  |
|  API 令牌 (Key) ──> 计费分组 ──> 模型 ──> 上游渠道  |  7×24 小时调用热力矩阵（≤24h 自动切24h柱图） |
|  (含 API Key 排行切换 Tab，直观定位哪个 Key 最费钱) |  底部自动总结峰值活跃时段（如 14:00 - 18:00）|
+-----------------------------------------------------+----------------------------------------------+
| [Row 5：模型用量全量明细表 (TanStack Table)]                    [🔍 搜索模型] [列显示] [导出 CSV]  |
|  模型图标+名称 | 调用次数 | 输入 Token | 输出 Token | 总 Token | 输入/输出比 | 消耗额度 & 占比 | 查日志 |
+----------------------------------------------------------------------------------------------------+
```

---

## 五、核心图表组件（VChart）详细实现方案

项目已内置 `@visactor/vchart` 与 `@visactor/react-vchart`，并提供 `@/lib/use-chart-theme`、`@/lib/theme-radius`、`@/lib/vchart` (`VCHART_OPTION`) 及 `getDashboardChartColors`。所有画像图表**严禁引入 ECharts / Recharts 等重复图表库**，统一按以下规范实现。

### 5.1 跨图表共享基础设施（必做）

#### 1. 统一模型色彩映射器 `buildModelColorMap`
同一页面中，趋势堆叠图、环形占比图、明细表左侧色点**必须让同一个模型保持完全相同的颜色**（按当前区间消耗额度降序分配色板，`Other` 固定使用中性灰）：

```ts
import { getDashboardChartColors } from '@/features/dashboard/lib/charts'

export const OTHER_MODEL_KEY = '__other__'
const OTHER_COLOR_LIGHT = '#94A3B8'
const OTHER_COLOR_DARK = '#64748B'

export function buildModelColorMap(
  modelsRankedByValue: readonly string[],
  resolvedTheme: 'light' | 'dark',
  topLimit = 8
): {
  topModels: string[]
  getColor: (modelOrOther: string) => string
} {
  const topModels = modelsRankedByValue.slice(0, topLimit)
  const palette = getDashboardChartColors(topModels.length + 1)
  const colorByModel = new Map<string, string>()
  topModels.forEach((model, idx) => {
    colorByModel.set(model, palette[idx % palette.length] ?? '#1664FF')
  })
  const otherColor =
    resolvedTheme === 'dark' ? OTHER_COLOR_DARK : OTHER_COLOR_LIGHT

  return {
    topModels,
    getColor: (key: string) =>
      key === OTHER_MODEL_KEY
        ? otherColor
        : (colorByModel.get(key) ?? otherColor),
  }
}
```

#### 2. 连续时间桶零值补齐 `fillContinuousBuckets`
数据库 `quota_data` 仅存储有消耗的小时，若某用户凌晨 `02:00 ~ 06:00` 无调用，直接传入稀疏点会导致 X 轴跳变或堆叠面积图错位。前端必须根据后端返回的 `meta.buckets`（已按 `tz` 生成完整连续时间轴）补齐 `0` 值点，并使用 `@/lib/time` 的 `formatChartTime(ts, granularity)` 生成横轴标签。

#### 3. 主题与数字格式化红线（防崩溃与防 Lint 报错）
- **延迟挂载防主题闪烁**：必须使用 `const { resolvedTheme, themeReady } = useChartTheme()`，在 `!themeReady` 时渲染固定高度 `<Skeleton />`，避免 VChart `ThemeManager` 异步加载期间以错误主题首屏绘制。
- **稳定 `key` 重建**：当 `chartType`（`bar` / `area`）、`breakdownMode`、`resolvedTheme` 变化时，组合为 `<VChart key={chartKey} spec={spec} options={VCHART_OPTION} />`，防止不同类型的 `ISpec` 原地 diff 引发内部状态异常。
- **Intl 语言码强制转换**：所有图表轴标签与 Tooltip 数值格式化必须复用 `@/lib/currency`（`formatQuotaWithCurrency`）和 `@/lib/format`（`formatNumber`、`formatCompactNumber`）；若需直接调用 `Intl.NumberFormat` 或 `toLocaleString`，语言参数**必须**先经过 `toIntlLocale(i18n.language)`（来自 `@/i18n/languages`），禁止传入 `zhCN` / `zhTW`。

---

### 5.2 图表 1：多模式时序趋势主图（`PortraitTrendChart`）

支持 **3 种指标**（`quota` 消耗额度 / `tokens` Token 数 / `requests` 请求次数）× **3 种拆解视角** × **2 种图形**（堆叠柱状图 `bar` / 平滑堆叠面积图 `area`）：

1. **视角 A — `by_model`（按模型堆叠，默认）**：
   - 将排名前 8 的模型保留独立系列，第 9 名及以后的模型自动归并为 `Other`（展示文案 `t('Other')`）；
   - 若管理员在环形图或表格中点击选中了单一 `selectedModel`，则只渲染该模型的高亮单系列曲线。
2. **视角 B — `token_io`（输入 / 输出 Token 构成堆叠）**：
   - 拆分为 `Prompt Tokens`（输入，主色调蓝）与 `Completion Tokens`（输出，青绿）两层堆叠（若存在历史未拆分行则动态追加第三层 `Unsplit Tokens`）；
   - Tooltip 自动计算并展示该时间桶的 **总 Token** 与 **输入/输出比（如 `78.2% / 21.8%`）**。
3. **视角 C — `period_compare`（当前周期 vs 上一周期环比组合图）**：
   - 使用 VChart `type: 'common'` 组合图：当前周期渲染半透明渐变面积/柱状图（`series[0]`），上一周期（`prev_totals_by_bucket` 按 `bucket_index` 对齐）渲染虚线折线图（`series[1]`，`line.style.lineDash: [5, 4]`），直观看出今天相比昨天每一小时的涨跌。

**核心 VChart Spec 生成逻辑（按模型堆叠柱状/面积图）：**

```ts
import type { ISpec } from '@visactor/vchart'

export function buildPortraitTrendSpec(params: {
  rows: Array<{
    timeLabel: string
    seriesKey: string
    seriesLabel: string
    value: number
    bucketTotal: number
  }>
  domainLabels: string[]
  colors: string[]
  chartType: 'bar' | 'area'
  chartRadius: number
  formatAxisValue: (val: number) => string
  formatTooltipValue: (val: number) => string
  totalLabel: string
}): ISpec {
  const isBar = params.chartType === 'bar'

  return {
    type: isBar ? 'bar' : 'area',
    data: [{ id: 'trend', values: params.rows }],
    xField: 'timeLabel',
    yField: 'value',
    seriesField: 'seriesLabel',
    stack: true,
    padding: { top: 16, right: 16, bottom: 8, left: 12 },
    color: {
      type: 'ordinal',
      domain: params.domainLabels,
      range: params.colors,
    },
    ...(isBar
      ? {
          barMaxWidth: 28,
          bar: {
            style: {
              stackCornerRadius: [params.chartRadius, params.chartRadius, 0, 0],
            },
          },
        }
      : {
          line: { style: { curveType: 'monotone', lineWidth: 2 } },
          area: { style: { curveType: 'monotone', fillOpacity: 0.22 } },
          point: { visible: params.rows.length <= 31, style: { size: 4 } },
        }),
    axes: [
      {
        orient: 'bottom',
        label: { autoHide: true, autoHideMethod: 'greedy' },
        domainLine: { visible: false },
        tick: { visible: false },
      },
      {
        orient: 'left',
        label: {
          formatMethod: (text) => params.formatAxisValue(Number(text) || 0),
        },
        grid: { style: { lineDash: [4, 4] } },
      },
    ],
    legend: {
      visible: true,
      orient: 'bottom',
      position: 'middle',
      maxRow: 2,
    },
    tooltip: {
      visible: true,
      dimension: {
        updateContent: (items) => {
          const sorted = [...(items ?? [])]
            .filter((item) => (Number(item.value) || 0) > 0)
            .sort((a, b) => (Number(b.value) || 0) - (Number(a.value) || 0))
          const bucketTotal = sorted.reduce(
            (acc, item) => acc + (Number(item.value) || 0),
            0
          )
          const formatted = sorted.map((item) => ({
            ...item,
            value: params.formatTooltipValue(Number(item.value) || 0),
          }))
          return [
            {
              key: params.totalLabel,
              value: params.formatTooltipValue(bucketTotal),
              hasShape: false,
            },
            ...formatted,
          ]
        },
      },
    },
  } as ISpec
}
```

---

### 5.3 图表 2：交互式模型构成环形图（`PortraitModelDonutChart`）

用于右侧 4 列卡片，采用**「上方环形图（带中心动态总计指标） + 下方 Top 6 进度列表」**的上下复合结构，兼顾视觉冲击力与精确数值可读性。

- **环形图 Spec 关键配置**：
  - `type: 'pie'`，`innerRadius: 0.66`，`outerRadius: 0.90`，`padAngle: 1.5`；
  - `pie.style.cornerRadius: Math.min(chartRadius, 6)`；
  - **中心指标卡 (`indicator`)**：默认主标题显示当前总消耗（如 `$25.90`）或当前聚焦模型名，副标题显示覆盖模型数（如 `7 个模型`）或该模型精确占比（如 `64.1%`）：
    ```ts
    indicator: {
      visible: true,
      trigger: 'hover',
      title: {
        visible: true,
        style: {
          text: selectedSlice ? selectedSlice.label : totalFormatted,
          fontSize: 18,
          fontWeight: 600,
        },
      },
      content: [
        {
          visible: true,
          style: {
            text: selectedSlice
              ? `${selectedSlice.shareText} · ${selectedSlice.valueFormatted}`
              : modelCountLabel,
            fontSize: 12,
          },
        },
      ],
    }
    ```
- **点击扇区跨图下钻绑定**：
  - 通过 `<VChart onReady={handleReady} ... />` 监听元素点击（同时在下方 Top 列表渲染原生 `<button>` 行，保证键盘无障碍访问也能触发相同的跨图过滤）：
    ```ts
    const handleChartReady = useCallback(
      (instance: IVChart) => {
        instance.off('click')
        instance.on('click', { level: 'mark' }, (params) => {
          const clickedModel = (params.datum as { modelKey?: string } | undefined)?.modelKey
          if (!clickedModel || clickedModel === OTHER_MODEL_KEY) return
          onToggleModelFilter(clickedModel)
        })
      },
      [onToggleModelFilter]
    )
    ```

---

### 5.4 图表 3：单用户调用流向桑基图（`PortraitFlowSankeyChart`）

**直接复用项目现有能力**：`web/src/features/dashboard/lib/flow.ts` 已实现完备的 `buildDashboardFlowData` 与 `buildFlowSankeySpec`。

- 在用户画像页中，将后端 `analytics.flows`（已限定 `user_id`）传入单用户流向构建器，隐藏冗余的 `User` 第一列，仅保留单用户内部链路阶段：
  - **普通管理员 (`Admin`) 四级流向**：`API 令牌 (Token)` ➔ `计费分组 (Group)` ➔ `模型 (Model)` ➔ `上游渠道 (Channel)`；
  - **超级管理员 (`Root`) 可选节点开关**：开启后展示 `节点 (Node)` ➔ `API 令牌` ➔ `计费分组` ➔ `模型` ➔ `上游渠道`。
- 卡片右上角提供 Tab 切换：`[流向桑基图]` | `[API 令牌排行]`，当该用户只有 1 个 Key 和 1 个渠道时可一键切到简洁的水平进度条排行视图。

---

### 5.5 图表 4：7×24 小时调用活跃热力图（`PortraitActivityHeatmapChart`）

帮助管理员一眼识别该用户是**“工作日白天人工开发”**、**“跨国海外时区用户”**还是**“7×24 全天候自动化爬虫/并发脚本”**：

- **自适应模式**：
  - 当所选时间跨度 `<= 48 小时`（如“今天”、“近 24 小时”、“昨天”）：自动渲染 **24 小时分时柱状图**（横轴 `00:00` ~ `23:00`）；
  - 当所选时间跨度 `> 48 小时`（如“近 7 天”、“近 30 天”、“本月”）：渲染 **7（周一~周日）× 24（0~23 时）VChart 热力矩阵图 (`type: 'heatmap'`)**。
- **VChart Heatmap Spec 关键实现**：

```ts
export function buildWeekdayHourHeatmapSpec(params: {
  cells: Array<{
    hourLabel: string      // '00' .. '23'
    weekdayLabel: string   // t('Mon') .. t('Sun')
    value: number          // 请求数或消耗额度
    metricLabel: string
    formattedValue: string
  }>
  hourDomain: string[]
  weekdayDomain: string[]
  resolvedTheme: 'light' | 'dark'
  chartRadius: number
}): ISpec {
  const colorRange =
    params.resolvedTheme === 'dark'
      ? ['#1E293B', '#1E3A8A', '#1D4ED8', '#3B82F6', '#60A5FA']
      : ['#F1F5F9', '#DBEAFE', '#93C5FD', '#3B82F6', '#1D4ED8']

  return {
    type: 'heatmap',
    data: [{ id: 'heatmap', values: params.cells }],
    xField: 'hourLabel',
    yField: 'weekdayLabel',
    valueField: 'value',
    padding: { top: 8, right: 12, bottom: 8, left: 8 },
    cell: {
      style: {
        cornerRadius: Math.min(params.chartRadius, 4),
        stroke: params.resolvedTheme === 'dark' ? '#0F172A' : '#FFFFFF',
        lineWidth: 2,
      },
    },
    color: {
      type: 'linear',
      range: colorRange,
    },
    axes: [
      {
        orient: 'bottom',
        type: 'band',
        domain: params.hourDomain,
        domainLine: { visible: false },
        tick: { visible: false },
      },
      {
        orient: 'left',
        type: 'band',
        domain: params.weekdayDomain,
        domainLine: { visible: false },
        tick: { visible: false },
      },
    ],
    tooltip: {
      visible: true,
      mark: {
        title: {
          value: (datum) =>
            `${(datum as { weekdayLabel?: string })?.weekdayLabel ?? ''} ${(datum as { hourLabel?: string })?.hourLabel ?? ''}:00`,
        },
        content: [
          {
            key: (datum) => (datum as { metricLabel?: string })?.metricLabel ?? '',
            value: (datum) => (datum as { formattedValue?: string })?.formattedValue ?? '0',
          },
        ],
      },
    },
  } as ISpec
}
```

---

### 5.6 微可视化组件：多资金池分段余额条与表格内联占比条

对于顶部「实时资产多资金池（钱包 / 订阅 / 签到赠金 / 邀请）」和底部明细表的「额度占比」，**不使用重型 Canvas 实例**，采用纯 Tailwind CSS 语义化分段比例条：

- 支持毫秒级首屏渲染、60fps 宽度过渡动画（`transition-[width] duration-300`）与高对比度暗色适配；
- 外层直接包裹项目现成的 `QuotaDetailsPopover`（`@/components/quota-details-popover`），点击或键盘激活即可弹出各资金池精确金额、最近到期时间与重置倒计时。

---

## 六、项目既有组件强制复用清单

前端研发在实现 `web/src/features/user-portrait/` 时，必须遵守 `web/AGENTS.md` 组件复用规范：

| 业务职责 | 必须复用的既有模块路径 |
| --- | --- |
| 页面骨架与区块动画 | `@/components/layout` (`SectionPageLayout`)、`@/components/page-transition` (`FadeIn`) |
| 任意用户远程搜索选择器 | `@/components/user-selector` (`UserSelector` — 严禁拉取全量用户目录) |
| 用户头像、分组与状态徽章 | `@/components/user-identity`、`@/components/group-badge`、`@/components/status-badge`、`@/components/copy-button` |
| 余额浮层拆解与管理员调额弹窗 | `@/components/quota-details-popover`、`@/features/users/components/user-quota-dialog` |
| 自定义时间范围选择器 | `@/components/datetime-picker` (`DateTimePicker`) + `@/lib/dayjs` |
| VChart 主题、圆角与配置 | `@/lib/use-chart-theme`、`@/lib/theme-radius`、`@/lib/vchart`、`@/features/dashboard/lib/flow` |
| 模型全量明细表格 | `@/components/data-table`（复用列排序、工具栏过滤、分页与列显隐） |
| 货币、数字与 Intl 语言码 | `@/lib/currency` (`formatQuotaWithCurrency`)、`@/lib/format` (`formatNumber`, `formatCompactNumber`)、`@/i18n/languages` (`toIntlLocale`) |
| 空状态、异常与接口校验 | `@/components/empty-state`、`@/components/error-state`、`@/lib/server-error-message` (`requireServerSuccess`) |

---

## 七、推荐目录结构与研发实施验收清单

### 7.1 新增/修改文件结构

```text
后端（Go）
├── model/
│   ├── usedata.go                 # QuotaData 新增 PromptTokens/CompletionTokens、联合索引、双层内存分桶与优雅刷盘
│   ├── log.go                     # RecordConsumeLog / RecordTaskBillingLog / Refund 同步写入输入输出 Token 与净额
│   └── user_portrait.go           # 单用户实时资产聚合 + 小时桶跨时区合并与环比计算
├── controller/
│   ├── user_portrait.go           # GetUserPortraitCandidates / GetUserPortraitSummary / GetUserPortraitAnalytics
│   └── user_portrait_test.go      # 聚焦回归测试（普通用户 403、内存实时增量合并、跨时区桶聚合、分级脱敏）
└── router/
    └── api-router.go              # 在 adminRoute 下挂载 3 个只读画像接口

前端（React + TypeScript）
├── web/src/routes/_authenticated/users/
│   └── portrait.tsx               # 管理员路由守卫 (ROLE.ADMIN) + URL Search Zod 校验
├── web/src/lib/
│   └── sidebar-registry.ts        # 在 users 菜单下注册 User portrait 子项 (requiredRole: ROLE.ADMIN)
├── web/src/features/users/components/
│   └── data-table-row-actions.tsx # 用户列表操作菜单增加「用户画像」快捷跳转
└── web/src/features/user-portrait/
    ├── index.tsx                  # 页面主容器（React.lazy + Suspense 懒加载重型图表）
    ├── api.ts                     # React Query 请求封装
    ├── types.ts                   # 前后端对齐 DTO 与图表状态类型
    ├── constants.ts               # 预设时间枚举、粒度选项、画像标签配置（i18n key）
    ├── lib/
    │   ├── time-range.ts          # 各预设时间段起止时间戳与连续桶生成
    │   ├── color-map.ts           # 全页统一的模型色彩分配器
    │   └── chart-specs.ts         # 趋势图、环形图、7x24 热力图、单用户桑基图 VChart ISpec 纯函数构建器
    ├── components/
    │   ├── portrait-command-bar.tsx
    │   ├── portrait-candidates-grid.tsx
    │   ├── portrait-identity-balance.tsx
    │   ├── portrait-kpi-strip.tsx
    │   ├── portrait-trend-chart.tsx
    │   ├── portrait-model-donut.tsx
    │   ├── portrait-flow-card.tsx
    │   ├── portrait-activity-heatmap.tsx
    │   └── portrait-models-table.tsx
    └── __tests__/
        ├── permissions.test.tsx   # 验证普通用户不可见/403 重定向
        ├── time-range.test.ts     # 验证今天/24h/周/月/自定义区间及跨时区连续桶补齐
        └── interaction.test.tsx   # 验证选人切换、模型点击跨图过滤与跳日志链接
```

### 7.2 研发与测试验收红线（指导开发自检）

1. **资源限制规范**：本地编译与测试必须前后端严格串行，不可并发构建；后端使用 `GOMAXPROCS=2 go build -p 1`，前端单 worker 执行测试。
2. **三数据库真实验证（强制）**：`QuotaData` 新增字段与联合索引必须在真实的 **SQLite、MySQL（>= 5.7.8）、PostgreSQL（>= 9.6）** 实例上同时验证：
   - 全新库初始化 + 旧库升级迁移各跑满 **2 次重启**，确认 `AutoMigrate` 幂等无重复 `ALTER TABLE`；
   - 验证单用户聚合 SQL 在三库下均正常命中 `idx_qdt_user_created` 且空数据时 `COALESCE(SUM(...), 0)` 不报错。
3. **JSON 规范**：后端业务代码必须统一使用 `common.Marshal` / `common.Unmarshal`，禁止直接调用 `encoding/json`。
4. **权限隔离验证**：用普通用户（`role = 1`）的 Session / Token 请求 `/api/user/portrait/*` 必须全部返回 `403`，前端访问 `/users/portrait` 必须重定向至 `/403` 且侧边栏不渲染入口。
5. **国际化与代码质量**：新增 UI 文案全部覆盖 `en, zh, zh-TW, fr, ja, ru, vi` 七种语言并执行 `bun run i18n:sync`，提交前通过 `bun run typecheck` 与 `bun run lint`。

</details>
