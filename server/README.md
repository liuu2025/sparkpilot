# Sparkpilot 后端开发环境

已实现抖音账号登录、凭证检测、置顶会话发送、运行记录和串行调度，入口为 `cmd/sparkpilot`。登录流程见 [LOGIN.md](LOGIN.md)，发送规则见 [AUTOMATION.md](AUTOMATION.md)。

平台只使用微信公众号验证登录，不创建默认账号或密码入口；登录方式见 [ACCOUNTS.md](ACCOUNTS.md)。先登录平台，再创建抖音登录会话。

已加入置顶会话只读 dry-run、检查点和错误截图，范围与当前安全阻断见 [AUTOMATION.md](AUTOMATION.md)。前后端接口统一记录在根目录 `contracts/openapi/`。

后端采用模块化单体，业务代码按 `identity`、`douyinaccount`、`automation`、`sendtask`、`scheduler`、`subscription` 和 `adminops` 划分。HTTP 主程序仍只有一个；每次浏览器自动化由同一二进制的受监管子进程执行。每个业务模块使用 `domain / application / adapters / module.go` 分层；业务说明见本目录各专题文档，接口边界见根目录 `contracts/`。

环境参考 https://github.com/liuu2025/douyin-spark 的 Dockerfile 和 Compose，参考提交为 `4d73385c6b233581d649e7c36f686bf006f7e2e3`。
使用 Debian 12 (bookworm)、Go 1.26、Node 24.11.1、Playwright 1.57.0 Chromium、Xvfb、x11vnc、noVNC、中文字体和 SQLite 工具。
开发镜像保留 Go 编译器；未来生产镜像可再拆分编译阶段。没有复用旧项目业务代码或账号配置。

在项目根目录执行：

```powershell
docker compose up -d --build
docker compose ps
docker compose logs --tail 50
docker compose exec server bash
docker compose exec server node docker/verify-environment.cjs
docker compose stop
docker compose start
```

容器名称：`sparkpilot-server`；镜像：`sparkpilot-server:environment`。
noVNC 开发桌面：http://127.0.0.1:6078/vnc.html （环境启动后为空桌面，浏览器由后续程序启动）。
6010 提供健康检查和登录 API；6020 分配给前端；6080–6099 为用户远程登录会话预留；6100 保留。
端口仅绑定本机。当前 noVNC 无密码，仅供本机开发。

真实发送采用两层控制：`SPARKPILOT_ENABLE_REAL_SENDING` 决定部署是否允许发送，SQLite 运行时总开关由管理员在前端控制。开发 Compose 允许前端控制，但数据库运行时开关默认关闭。关闭时仍可保存自动化设置和运行只读检查，调度器不会入队或发送消息。

`server/` 挂载到 `/workspace`；数据卷 `sparkpilot_sparkpilot-data` 挂载到 `/data`。
业务数据库为 `/data/app.sqlite`，不需要 PostgreSQL 或 Redis 容器。表结构、旧 JSON 迁移和保留规则见 [DATABASE.md](DATABASE.md)。
旧容器已删除，原有镜像和数据卷未清理。新环境不挂载旧数据或本机 Edge 登录资料。

Playwright 环境变量：

```text
PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
PLAYWRIGHT_DRIVER_PATH=/ms-playwright-go/1.57.0
DISPLAY=:99
```

后续若使用 Go 客户端，应与 Playwright 1.57.0 匹配（参考项目为 playwright-go v0.5700.1）。

如果构建时需要 Clash 代理，使用以下命令（代理只用于构建下载，不写入容器运行环境）：

```powershell
$env:HTTP_PROXY = 'http://127.0.0.1:7897'
$env:HTTPS_PROXY = 'http://127.0.0.1:7897'
docker compose build --build-arg HTTP_PROXY=http://host.docker.internal:7897 --build-arg HTTPS_PROXY=http://host.docker.internal:7897 --build-arg NO_PROXY=mirrors.ustc.edu.cn
docker compose up -d
```

基础镜像拉取使用 Docker Desktop 的代理配置，和以上构建参数分开。

## 独立验证

使用独立配置和合成数据验证环境，不复用实际账号或运行资料。

## 外部协议弹窗配置

已沿用参考仓库 `docker/chromium-policy/block-external-protocols.json`：
允许 HTTP、HTTPS、WebSocket、Blob、Data URL，阻止其他协议，避免调用外部应用时的 `xdg-open` 确认弹窗。
策略随镜像安装到 Chromium、Chrome、Chrome for Testing 的 managed policy 目录，重新构建后保留。
2026-09-27 已确认有头、无头 Chromium 均按策略拦截测试外部协议（`ERR_BLOCKED_BY_ADMINISTRATOR`），本地 HTTP/Data 页面可正常打开。
这项策略不处理网站验证码、短信验证或 HTTPS 证书错误。通配阻止也会限制 `chrome://policy` 等内部页面。

## 手动测试容器

`sparkpilot-browser-test` 使用同一环境镜像，启动独立 Chromium 并打开抖音聊天页。
访问 http://127.0.0.1:6079/vnc.html?autoconnect=true&resize=scale 即可操作。
开发容器与测试容器共享 `sparkpilot_login-state` 卷，分别以读写和只读方式挂载 `/login-state`。
登录模块在恢复验证通过后原子写入 Playwright storageState 格式的 `/login-state/storage-state.json`；凭证文件不存在时测试浏览器以未登录状态启动。
执行 `docker compose restart browser-test` 可加载最新快照，会结束当前手动浏览器会话。
手动测试中的登录或修改不写回共享快照，当前会话状态在容器重启后丢弃，两个浏览器不共享用户资料目录。
