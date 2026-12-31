# 个人基金投资组合与收益管理系统

轻量级个人基金持仓与收益管理工具。后端 Go + Gin + GORM + SQLite，前端 React + TypeScript + Tailwind CSS + ECharts，前后端分离、单体后端，支持单管理员登录与公网部署。

## 核心特性

- 通过基金代码自动识别基金资料（支持 A / B / C 等各类基金，含货币基金）
- 交易日历全自动同步（由基准基金净值日期推导，无需人工维护节假日表）
- 买入/卖出交易管理：T 日判断（15:00 为界）、T+1 预计确认、实际确认数据优先
- 申购费/赎回费手动填写，自动计入份额与赎回金额计算
- 移动加权平均成本、已实现/未实现收益、现金分红与红利再投资
- 初始持仓数据参与计算（录入功能已停用，历史数据可查看/删除）
- 正式净值增量同步（幂等），缺失净值不伪造收益
- Dashboard：资产/收益汇总、趋势图、分类配置
- 前端亮色/暗色主题切换

## 目录结构

```
backend/          Go 后端（详见 internal/ 各包注释）
frontend/         React 前端（Vite 构建）
backend/web/      前端构建产物（后端直接托管，可选）
```

## 快速开始

### 后端

```bash
cd backend
cp config/config.json.example config/config.json   # 可选，均有默认值

# 首次启动需通过环境变量提供初始管理员（仅首次创建账号时使用，不落盘）
FUN_ADMIN_USERNAME=admin FUN_ADMIN_PASSWORD='你的强密码' go run ./cmd/server
```

默认监听 `:8080`，数据文件在 `backend/data/fund.db`（权限 0600）。
首次启动自动同步交易日历。

### 前端

```bash
cd frontend
npm install
npm run dev        # 开发（代理 /api 到 :8080）
npm run build      # 构建到 dist/
cp -r dist ../backend/web   # 交给后端托管（生产单进程部署）
```

构建后放入 `backend/web/` 后，后端直接托管前端页面（SPA 路由自动回退 index.html）。

## 配置项（config/config.json 或环境变量）

| 配置 | 环境变量 | 默认 | 说明 |
|---|---|---|---|
| addr | FUN_ADDR | :8080 | 监听地址 |
| data_dir | FUN_DATA_DIR | data | SQLite/备份目录 |
| timezone | FUN_TIMEZONE | Asia/Shanghai | 业务时区 |
| web_dist | — | web | 前端产物目录 |
| session_ttl_hours | FUN_SESSION_TTL_HOURS | 168 | 会话有效期 |
| secure_cookie | FUN_SECURE_COOKIE | false | HTTPS 下置 true |
| — | FUN_ADMIN_USERNAME | — | 初始管理员账号（仅首次） |
| — | FUN_ADMIN_PASSWORD | — | 初始管理员密码（仅首次） |
| nav_sync_cron | — | 0 21 * * * | 净值同步（每日 21:00） |
| calendar_cron | — | 30 8 * * * | 交易日历同步 |
| info_sync_cron | — | 30 3 * * * | 基金资料更新 |
| missing_cron | — | 0 6 * * * | 净值缺失检查 |
| dividend_cron | — | 30 21 * * * | 分红同步（每日 21:30） |
| backup_cron | — | 0 16 * * * | 数据库备份（保留 7 份于 data/backups） |
| update_repo | FUN_UPDATE_REPO | （空） | GitHub 仓库 `owner/repo`，用于在线检查与更新 |
| — | FUN_UPDATE_TOKEN | — | 可选：GitHub Token（私有仓库或提高 API 限额） |

定时任务一律按 `timezone`（默认 Asia/Shanghai，北京时间）触发，与服务器系统时区无关。
各任务触发时间也可在"设置"页直接修改（每日 HH:mm），保存后立即生效并优先于此处配置。

## 在线更新（GitHub Releases）

网页端"设置 → 版本与更新"可检查新版本并一键更新（下载 `fund-app.tar.gz` → 校验解压 → 替换二进制与 `web/` → 原地重启进程）。侧边栏在发现新版本时显示提示。

### 首次接入

1. 在 GitHub 创建仓库（如 `yourname/fund`），推送代码：
   ```bash
   git remote add origin git@github.com:yourname/fund.git
   git push -u origin main
   ```
2. 服务器 `config.json` 增加 `"update_repo": "yourname/fund"`（或环境变量 `FUN_UPDATE_REPO=yourname/fund`），重启服务。

### 发布新版本

```bash
./scripts/package.sh v1.0.1        # 构建并生成 fund-app.tar.gz（版本号注入二进制）
gh release create v1.0.1 fund-app.tar.gz --title "v1.0.1" --notes "更新说明"
# 或网页创建 Release：Tag 填 v1.0.1，上传 fund-app.tar.gz
```

- 版本号以 Release 的 tag 为准（`v1.0.1` 形式），更新资产名固定为 `fund-app.tar.gz`。
- 服务器二进制由脚本注入版本号；手工 `go build` 未注入时为 `dev`（会始终提示有新版）。
- 更新由已登录的管理员在网页端触发，需服务器可访问 `api.github.com` 与 `github.com` 下载。
- 更新会替换 `fund-server`（可执行文件所在目录）与 `web_dist`（默认当前目录下 `web/`）并重启进程；数据目录 `data/` 不受影响。建议在 systemd `Restart=always` 下运行。

## 数据源说明（已实测，主备冗余）

| 数据 | 主源 | 备用源 | 说明 |
|---|---|---|---|
| 基金列表/名称/类型 | fund.eastmoney.com/js/fundcode_search.js | jbgk 基本概况页 | 添加基金时识别 |
| 单位/累计净值 | pingzhongdata/{code}.js（全量） | api.fund.eastmoney.com/f10/lsjz（JSON 分页） | 增量存储，不拉全量历史 |
| 基金经理 | pingzhongdata | jbgk | 双源合并 |
| 公司/成立日期/基准 | fundf10.eastmoney.com/jbgk_{code}.html | — | HTML 解析 |
| 分红记录 | fundf10.eastmoney.com/fhsp_{code}.html | — | HTML 解析 |
| 交易日历 | 基准基金（000001/110022/000311）净值日期并集 | 上证指数日 K 线（push2his） | 净值日期即交易日，全自动 |

- 任一主源失败自动降级备用源；净值同步幂等，单只失败不影响其他基金。
- 天天基金盘中估值接口（fundgz）与 F10 历史净值页面接口已失效，V1 不提供盘中估值（需求中为可选项）。

## 计算规则要点

- 金额/份额/净值全程 decimal 定点数（SQLite TEXT 存储），不用 float 计算
- 买入确认份额 =（申购金额 − 申购费）/ T 日单位净值；卖出到账 = 份额 × T 日净值 − 赎回费
- 买入份额自 T 日（交易日）起计入市值（买入价即 T 日净值，当日无价差收益），收益自下一净值日起算
- 可卖出份额与分红权益自确认日（income_start_date）起算
- 当日收益 = 当日市值 − 前一净值日市值 − 当日净投入（买入金额 − 卖出到账），买卖价差与费用自动计入
- 卖出按卖出前移动加权平均成本分摊，已实现收益保留
- 现金分红单独计收益；红利再投资只增份额不重复计收益
- 卖出校验使用该 T 日已确认生效份额，未确认交易不计入持仓
- 净值缺失时保留缺失状态，不伪造市值与收益

## 测试

```bash
cd backend && go test ./...
```

覆盖：T 日判断全场景（临界 15:00/周末/节假日）、份额计算、移动加权成本、
部分/全部卖出、现金分红与红利再投资、净值缺失、历史修改重算、
真实接口解析（testdata 为实测抓取的响应样本）、卖出日期生效回归测试。
