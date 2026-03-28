# AGENTS

## 目标

本项目是一个面向新闻场景的小型搜索引擎。所有代理在改动代码前都必须优先维护这三个目标：

- 及时：抓取后尽快可搜
- 精准：正文抽取和排序尽量稳定
- 可演进：第一版简单，但边界要清楚

## 架构约束

- 采用 DDD 分层：`domain`、`application`、`infrastructure`、`interfaces`
- 不允许在 HTTP 层直接拼 ES 查询并绕过应用服务
- 不允许在 `domain` 中引入 Playwright、Elasticsearch、HTTP 框架等基础设施依赖
- URL 规范化逻辑必须统一复用，不能在多处各写一套

## 修改原则

- 新增搜索排序因子时，先改 `application/search` 端口与用例，再改 ES 实现
- 新增抓取字段时，必须同时更新：
  - 领域模型
  - ES mapping
  - API 返回 DTO
  - `docs/ddd-design.md`
- 涉及索引结构变更时，必须说明重建索引或迁移策略

## 代码风格

- Go 代码保持小接口、低耦合
- 优先标准库，避免无必要依赖
- 前端保持单页简洁，不引入多余状态管理
- 所有配置通过 `configs/app.yaml` 或环境变量覆盖，不要硬编码

## 运行约定

- ES 地址默认是 `http://localhost:9200`
- API 默认监听 `:8080`
- 前端默认使用 Vite 开发服务器
- crawler 入口从 `configs/seeds.yaml` 读取种子 URL

## 交付约定

- 任何代理完成改动后，应至少执行能覆盖本次修改面的构建或测试
- 如果因为依赖或环境限制无法验证，需要明确说明未验证部分
