# Sparkpilot 抖音助手

Sparkpilot 用于管理已获授权的抖音账号，为置顶会话安排定时消息，并记录每次运行的对象、结果与处理方式。平台账号通过微信公众号验证码登录，业务系统只保存自身账号、抖音号配置与运行记录。

当前代码版本为 **v0.8.1 可测试版本**。生产环境通过 Docker 部署到 `app.example.test`，当前线上版本与升级记录见 [部署与运维](https://github.com/liuu2025/sparkpilot/blob/main/docs/部署指南.md)。

## 主要功能

- 微信公众号验证码登录，支持网页取码和公众号取码两种流程
- 抖音号登录、绑定、重新登录、取消登录以及凭证状态检测
- 只向抖音置顶会话发送定时消息
- 快速扫描与兜底精确发送，并记录每个对象的执行模式
- 支持单换行、连续空行和可选的真实发送时间
- 平台账号共享的每日免费额度、永久额度、套餐资格与任务队列控制
- 管理员直接发放套餐、长期授权、套餐与额度卡密及联系方式管理
- 用户运行记录、详情统计以及管理员全局查询和协助处理
- 适配手机、平板和电脑的响应式界面，支持浅色、深色与跟随系统

## 技术栈

- 后端：Go 模块化单体、SQLite
- 前端：Vue 3、TypeScript、Vite、Element Plus
- 浏览器自动化：Playwright、Chromium、Xvfb、noVNC
- 部署与开发环境：Docker Compose
- 接口契约：OpenAPI 3.1

## 目录结构

```text
sparkpilot/
├─ server/       Go 后端、调度器和浏览器自动化
├─ web/app/      Vue 3 正式前端
├─ contracts/    OpenAPI 契约与前后端协作说明
├─ compose.yaml  本机开发与测试环境
├─ compose.prod.yml  生产容器编排
├─ Dockerfile.production  生产镜像构建
├─ Caddyfile     正式域名与 HTTPS 入口
└─ .env.example  外部验证码中枢配置示例
```

## 本机启动

需要安装 Docker Desktop、Node.js 24 和 npm。

1. 复制配置模板并填写中枢通信密钥：

   ```powershell
   Copy-Item .env.example .env
   ```

2. 构建正式前端：

   ```powershell
   Set-Location web/app
   npm ci
   npm run build
   Set-Location ../..
   ```

3. 构建并启动后端容器：

   ```powershell
   docker compose up -d --build server
   docker compose ps
   ```

4. 打开合并入口：[http://127.0.0.1:6010](http://127.0.0.1:6010)。

前端开发时可单独运行 Vite，`/api` 会代理到本机 6010 端口：

```powershell
docker compose up -d server
Set-Location web/app
npm run dev
```

开发入口为 [http://127.0.0.1:6020](http://127.0.0.1:6020)。正式环境只需发布 `web/app/dist`，无需常驻 Node 或 Vite 进程。

## 配置项

| 变量 | 说明 |
| --- | --- |
| `SPARKPILOT_VERIFICATION_HUB_URL` | 微信公众号验证码中枢地址 |
| `SPARKPILOT_VERIFICATION_HUB_PROJECT` | 中枢项目英文标识，当前为 `sparkpilot` |
| `SPARKPILOT_VERIFICATION_HUB_KEY` | 中枢通信密钥，必须仅保存在本机或服务器环境变量中 |

可选中枢卡密使用独立的 `SPARKPILOT_CARD_HUB_URL`、`SPARKPILOT_CARD_HUB_APP_ID`、`SPARKPILOT_CARD_HUB_KEY`、`SPARKPILOT_CARD_HUB_QUOTA_ENTITLEMENT`、`SPARKPILOT_CARD_HUB_QUOTA_UNIT`。默认留空，本项目管理员仍可生成本地卡密；配置和恢复规则见 [套餐与卡密](docs/后端/套餐与卡密.md)。公众号中枢需支持v2，短期恢复密钥 `/data/identity/hub-recovery.key` 必须随数据库备份。

不要提交真实 `.env`、通信密钥、SQLite 数据库、抖音登录凭据或浏览器 storage state。

## 验证

后端：

```powershell
Set-Location server
go test ./...
```

前端：

```powershell
Set-Location web/app
npm run lint
npm run build
npm test
```

持续集成只运行静态检查、构建和单元测试，不连接真实抖音账号，也不会执行真实发送。

## 数据与使用边界

- SQLite 数据和浏览器登录状态保存在 Docker 数据卷中，不属于源码仓库。
- 仅应管理本人账号或已经获得明确授权的账号。
- 抖音网页结构或风控策略变化时，浏览器自动化可能需要同步适配。
- 本项目与抖音及其关联公司无隶属、合作或背书关系。

## 文档

- [文档索引](docs/README.md)
- [后端开发与运行说明](docs/后端/开发与运行.md)
- [账号体系](docs/后端/平台账号.md)
- [自动化与发送规则](docs/后端/自动化与发送.md)
- [数据库说明](docs/后端/数据库.md)
- [抖音登录流程](docs/后端/抖音登录.md)
- [正式前端说明](docs/前端/开发与构建.md)
- [前后端接口契约](docs/接口/README.md)
- [生产部署、升级与回滚说明](https://github.com/liuu2025/sparkpilot/blob/main/docs/部署指南.md)

## 版本与许可证

版本号遵循语义化版本规范，变更记录见 [CHANGELOG.md](CHANGELOG.md)。当前仓库暂未指定开源许可证。
