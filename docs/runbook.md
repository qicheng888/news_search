# Runbook

## 依赖

- Go 1.26+
- Node 24+
- Elasticsearch 9.x
- Playwright Chromium

## 启动顺序

1. `make tidy`
2. `cd frontend && npm install`
3. `go run github.com/playwright-community/playwright-go/cmd/playwright install chromium`
4. `chmod +x ./deploy.sh`
5. `./deploy.sh start all`
6. `./deploy.sh status all`

## 服务端口

- frontend: `9940`
- api: `9941`
- crawlerd: `9942`
- rankerd: `9943`

## 部署脚本

- 启动全部：`./deploy.sh start all`
- 停止全部：`./deploy.sh stop all`
- 重启单个服务：`./deploy.sh restart api`
- 查看状态：`./deploy.sh status all`

说明：

- 当前脚本针对 macOS，使用 `launchctl` 托管 `frontend`、`api`、`crawlerd`、`rankerd`。

日志目录：

- `.runtime/logs/frontend.log`
- `.runtime/logs/api.log`
- `.runtime/logs/crawlerd.log`
- `.runtime/logs/crawlerd.log.1`
- `.runtime/logs/crawlerd.launchd.log`
- `.runtime/logs/rankerd.log`

`crawlerd` 日志说明：

- `.runtime/logs/crawlerd.log` 是业务滚动日志
- `.runtime/logs/crawlerd.log.1`、`.2` 等是历史轮转文件
- `.runtime/logs/crawlerd.launchd.log` 仅保留 launchd stdout/stderr
- 业务日志会记录 `worker` 编号、抓取 URL、成功/失败状态、失败阶段和耗时

抓取新鲜度配置：

- `configs/app.yaml` 中的 `crawl.recrawl_after_seconds`
- 默认值是 `86400`，即 1 天

抓取调度配置：

- `crawl.scheduler.host_recent_window_seconds`
  统计站点“短时间高频抓取”的时间窗口
- `crawl.scheduler.hot_host_threshold`
  时间窗口内超过多少次抓取后开始降权
- `crawl.scheduler.hot_host_penalty`
  热门站点的降权强度
- `crawl.scheduler.new_host_bonus`
  新发现站点的加权分
- `crawl.scheduler.max_host_inflight`
  单个站点允许的并发抓取上限

launchd 配置目录：

- `.runtime/launchd/`

## 常见问题

### 1. Playwright 浏览器未安装

表现：

- crawler 启动时报找不到浏览器

处理：

- 执行：
  `go run github.com/playwright-community/playwright-go/cmd/playwright install chromium`

### 2. ES 索引存在但结果为空

排查：

- 确认 `make run-crawler` 已执行
- 确认 `http://localhost:9200/news_documents/_count`
- 如果只做全文搜索但没有权重，可先执行 `make run-ranker`

### 3. 抓取内容为空

原因通常是：

- 页面强依赖登录或地区限制
- 反爬
- 主体节点选择器不稳定

建议：

- 先替换 seeds 到可公开访问的新闻站点
- 根据目标站点微调抽取脚本
