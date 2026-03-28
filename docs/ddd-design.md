# 新闻搜索引擎 DDD 设计

## 1. 目标

这个系统面向“小而精”的新闻搜索场景，目标规模为每天 10 万到 100 万条 URL 入库，核心诉求是：

- 及时：抓到后尽快可搜。
- 精准：正文抽取尽量稳定，排序兼顾全文相关性和页面权重。
- 可演进：先用 PageRank 打底，后续逐步叠加站点权威度、时效衰减、点击反馈。

## 2. 统一语言

- Seed：初始化抓取入口 URL。
- Frontier：待抓取 URL 集合。
- Snapshot：Playwright 抓取后的页面快照。
- ExtractedPage：抽取后的结构化页面内容。
- NewsDocument：用于检索与排序的新闻文档。
- LinkGraph：页面间链接图。
- RankScore：页面权重，第一版为 PageRank。

## 3. 有界上下文

### 3.1 Crawl Context

职责：

- 从配置文件读取种子 URL。
- 维护本轮抓取队列和去重集合。
- 控制抓取范围，只在允许的 host 范围内扩散。

核心命令：

- `BootstrapSeeds`
- `CrawlURL`

输出事件：

- `PageFetched`
- `PageSkipped`

### 3.2 Extraction Context

职责：

- 通过 Playwright 渲染页面。
- 提取标题、站点名、发布时间、主体文本、出链。
- 对 URL 做规范化与去噪。

核心对象：

- `Snapshot`
- `ExtractedPage`

### 3.3 Indexing Context

职责：

- 把 `ExtractedPage` 转成 `NewsDocument`。
- 写入 ES 索引。
- 保障搜索索引映射和刷新策略。

聚合根：

- `NewsDocument`

### 3.4 Ranking Context

职责：

- 从已索引文档构建链接图。
- 执行第一版 PageRank。
- 回写 `pagerank` 到 ES。

后续演进：

- 域名权威度
- 发布时间衰减
- 新鲜度补偿
- 用户行为反馈

### 3.5 Search Context

职责：

- 接收用户关键词。
- 在 ES 上做全文召回。
- 使用 `pagerank` 与时效因子重排。
- 返回结构化搜索结果。

## 4. 聚合与实体

### 4.1 NewsDocument 聚合

字段建议：

- `id`：由规范化 URL 生成的稳定哈希
- `url`
- `host`
- `title`
- `site_name`
- `summary`
- `content`
- `lang`
- `published_at`
- `crawled_at`
- `updated_at`
- `out_links`
- `pagerank`
- `content_hash`

不变量：

- URL 必须规范化。
- `title`、`content` 为空时不入库。
- `pagerank` 缺省值为 `0`。

### 4.2 LinkGraph 实体

字段：

- `source_url`
- `target_urls`

约束：

- 只保留系统已抓到的节点之间的边。
- 同一 source 的重复边需要去重。

## 5. 应用层服务

### 5.1 CrawlService

输入：

- 种子 URL 列表
- 抓取限制参数

流程：

1. 读取 seeds
2. URL 规范化
3. 过滤已存在文档
4. Playwright 抓取并抽取
5. 入库 `NewsDocument`
6. 将新发现的 URL 放入本轮 frontier

### 5.2 RankService

流程：

1. 从 ES 拉取文档的 `url` 和 `out_links`
2. 构建图
3. 跑 PageRank
4. 批量更新 `pagerank`

### 5.3 SearchService

流程：

1. 构造 ES `multi_match`
2. 使用 `function_score` 混合相关性、PageRank、新鲜度
3. 返回搜索结果页

## 6. 基础设施设计

### 6.1 Elasticsearch

索引：`news_documents`

建议设置：

- `number_of_shards: 1`
- `number_of_replicas: 0`
- `refresh_interval: 1s`

原因：

- 当前规模属于单实例可承受范围。
- 优先保证写入后秒级可搜。

字段映射关键点：

- `title`、`summary`、`content` 用 `text`
- `url`、`host`、`lang`、`out_links` 用 `keyword`
- `published_at`、`crawled_at` 用 `date`
- `pagerank` 用 `float`

### 6.2 Playwright

策略：

- 默认使用 Chromium headless。
- 等待 `domcontentloaded` 后执行抽取脚本。
- 优先抽取 `article`、`main` 等主体节点。
- 退化策略为 `document.body.innerText`。

### 6.3 Frontend

Vue 页面只做一件事：输入关键词并展示结果。

页面职责：

- 请求 `/api/v1/search`
- 展示标题、站点、摘要、时间和 URL
- 标记 `pagerank`，方便调试排序效果

## 7. 排序设计

第一版排序函数：

`final_score = text_score + pagerank_boost + freshness_boost`

解释：

- `text_score` 负责匹配用户意图
- `pagerank_boost` 负责页面权威度
- `freshness_boost` 负责新闻时效性

ES 实现建议：

- `multi_match`：`title^4`, `summary^2`, `content`
- `field_value_factor`：对 `pagerank` 加权
- `gauss`：对 `crawled_at` 做衰减

## 8. 实时性设计

实时性优先级：

1. 抓取完成后立即写入 ES
2. ES 以 1 秒刷新间隔提供近实时查询
3. PageRank 独立周期性刷新，不阻塞索引链路

为什么分离：

- 正文入库必须快，不能被图计算拖慢。
- 排名权重允许“稍后变准”，正文检索必须“先可用”。

## 9. 吞吐与容量预估

按每天 10 万到 100 万 URL 估算：

- 平均每秒约 1 到 12 条，峰值按 5 到 10 倍设计
- 抓取并发建议从 8 到 32 开始调优
- ES 单索引单分片足够支撑第一版

第一版瓶颈通常不在 ES，而在：

- Playwright 渲染成本
- 反爬策略
- 主体抽取质量

## 10. 演进路线

第二版建议：

- frontier 持久化到 Redis Streams 或 JetStream
- 增量 PageRank 或小时级离线计算
- 站点级质量分
- 去重与近重复聚类
- query suggestion 和热点缓存

## 11. 目录与分层约束

- `domain`：只表达业务概念和规则
- `application`：编排用例，不直接依赖 HTTP
- `infrastructure`：对 ES、Playwright 的具体实现
- `interfaces`：HTTP API 和 DTO

禁止事项：

- HTTP 层直接写 ES
- 基础设施层反向依赖接口层
- 在 `domain` 中写框架细节
