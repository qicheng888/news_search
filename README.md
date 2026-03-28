# News Search

一个面向新闻场景的小而精搜索引擎骨架，技术栈为 Go、Vue、Elasticsearch、Playwright。

第一版目标：

- 从配置文件读取种子 URL，使用 Go Playwright 抓取页面。
- 抓取并发可配置，默认并发数为 `10`。
- 页面“过旧”阈值由 `crawl.recrawl_after_seconds` 控制，默认 `86400` 秒，也就是 1 天。
- 调度器会对短时间内高频抓取的站点降权，并对新发现站点加权，参数在 `crawl.scheduler` 下配置。
- 提取页面主体内容、标题、站点信息和出链。
- 将文档实时写入 Elasticsearch。
- 以全文相关性 + `pagerank` + 新鲜度进行搜索排序。
- 通过独立 ranker 任务计算第一版页面权重。
- 提供统一部署脚本管理 frontend、api、crawlerd、rankerd。

## 项目结构

- `cmd/api`：搜索 API。
- `cmd/crawler`：种子抓取与增量抓取入口。
- `cmd/ranker`：PageRank 计算入口。
- `cmd/crawlerd`：周期抓取守护进程。
- `cmd/rankerd`：周期 PageRank 守护进程。
- `internal/domain`：领域模型。
- `internal/application`：应用服务与端口。
- `internal/infrastructure`：ES、Playwright 等基础设施实现。
- `internal/interfaces`：HTTP 接口。
- `frontend`：Vue 搜索页。
- `docs`：DDD 设计与运行说明。

## 快速开始

1. 确认本地 ES 可访问：`http://localhost:9200`
2. 安装 Go 依赖：`make tidy`
3. 安装前端依赖：
   `cd frontend && npm install`
4. 安装 Playwright Chromium：
   `go run github.com/playwright-community/playwright-go/cmd/playwright install chromium`
5. 启动全部服务：
   `./deploy.sh start all`
6. 查看状态：
   `./deploy.sh status all`

## 默认端口

- Frontend：`http://localhost:9940`
- API：`http://localhost:9941`
- crawlerd：`http://localhost:9942`
- rankerd：`http://localhost:9943`
- Elasticsearch：`http://localhost:9200`

## 备注

- 当前代码是第一版可运行骨架，优先打通抓取、抽取、索引、排序、检索全链路。
- 实时性通过 ES `refresh_interval=1s`、抓取即写入、搜索侧新鲜度加权来保证。
- 更完整的上下文、聚合边界和演进方案见 `docs/ddd-design.md`。
- 后台服务统一由 `deploy.sh` 管理。在当前 macOS 环境下，脚本使用 `launchctl` 托管进程。
- 日志输出到 `.runtime/logs/`，launchd 配置输出到 `.runtime/launchd/`。
- `crawlerd` 使用进程内滚动日志，业务日志写入 `.runtime/logs/crawlerd.log`，轮转文件为 `.runtime/logs/crawlerd.log.1`、`.2` 等。
