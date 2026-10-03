# 抖音账号登录模块

这是模块化单体中的抖音账号登录模块。正式 Vue 前端位于 `web/app`，旧的 `web/testweb` 只保留作历史测试工具。

平台账号接入后，本页所有抖音登录接口都需要平台 Cookie；先按 [ACCOUNTS.md](ACCOUNTS.md) 完成微信公众号验证。下方旧调用示例需加 `-WebSession $platform`。

## 目录与依赖方向

```text
server/
  cmd/sparkpilot/main.go                  程序入口
  internal/host/server.go                 HTTP 服务、退出处理、本机访问限制
  internal/modules/douyinaccount/
    domain/login.go                      账号、会话、状态、操作
    application/ports.go                  浏览器和存储接口
    application/service.go                创建、查询、输入、取消
    application/flow.go                   登录状态机与凭证发布顺序
    adapters/browser/                    Playwright、聊天页探测与短信操作
    adapters/httpapi/                    HTTP 接口、二维码解析
    adapters/loginruntime/               独立Xvfb、VNC、noVNC和端口租约
    adapters/sqlite/                     按 UID 保存账号、凭证和管理顺序
    adapters/storage/                    旧 JSON 迁移实现与回归测试
    module.go                            模块组装
```

`domain` 不依赖其他层；`application` 只依赖领域类型和接口；适配层实现外部交互。没有添加尚未使用的调度、发送、系统用户等占位模块。

## 流程

1. POST 创建登录会话，为它分配独立Xvfb、临时目录和带密码的noVNC入口，再启动Chromium直接访问 `https://www.douyin.com/chat?isPopup=1`。聊天页本身会在未登录时显示扫码弹窗，不再预先加载较重的精选页。
2. 从登录弹窗提取原始二维码，图片变化时更新 `qr_version`。手机唤端接口保留二维码内原始的抖音HTTPS地址，并生成 `snssdk1128://webview` 与 `aweme://webview` 两种App路由。直接打开原始HTTPS短链可能最终停留在 `api.amemv.com` 的扫码提示页，因此前端不会再把原始地址当成免扫码入口。
3. 用户扫码或手机打开链接并确认。网站要求额外验证时，状态进入 `waiting_verification`；用户可以在开发容器 noVNC 操作，也可以显式选择短信、提交验证码、请求重发。
4. 登录和验证弹窗消失后，继续在当前聊天页等待IM模块初始化，再从IM Context的 `usersInfoStore.curLoginUserInfo` 读取 `uid`、`uniqueId`（缺失时取 `shortId`）和 `nickname`，连续三次一致才继续。没有信息时持续等待，不能直接判定凭证失效。
5. 账号身份连续稳定后，继续等待“保存登录信息”弹窗消失、IM会话仓库完成加载，并确认首条会话已经渲染；状态再稳定3秒后，从当前已登录 BrowserContext 直接导出 Playwright storageState，保存账号并标记 `logged_in`。没有会话的空账号在会话仓库明确加载完成后也可继续。
6. 不要求点击网站“保存登录信息”开关。不会操作聊天输入框或发送消息。

## 唯一归属和账号转移

- 同一个抖音 UID 同一时刻只属于一个平台账号。
- 相同平台账号重新登录只刷新凭证和昵称。
- 其他平台账号完成上述完整登录、聊天数据稳定并成功保存凭证后，管理权原子转移到新平台账号；不能只凭二维码已扫描、昵称或公开抖音号触发转移。
- 普通新所有者已经管理两个有效抖音号时转移失败，旧归属和旧凭证保持不变；管理员不受数量限制。
- 转移保留自定义消息、固定时间、运行记录和未过期截图，关闭自动发送；旧所有者立即失去访问。
- 尚未开始的旧任务取消，已经运行的任务继续完成。套餐不转移，当天目标额度不清零。
- 初次绑定、重新绑定和跨账号转移写入归属历史，不保存 Cookie 或二维码内容。

全系统最多同时运行两个登录会话，每个平台账号最多一个；同一用户重复创建时恢复原会话。两个名额都占用时不排队，接口返回中文容量提示，由用户稍后重试。程序取得并向前端提供有效二维码时开始五分钟总倒计时；扫码确认、人工验证、短信验证、聊天模块初始化、账号识别、登录状态稳定、凭证导出和保存都共用这一个截止时间，不再给各业务步骤设置更短的提前失败时间。二维码出现前仍保留一分钟启动保护，防止浏览器基础设施异常时永久占用名额。取消、总时限到期、成功或确定失败都会关闭浏览器和独立远程桌面并释放名额。会话状态保存在内存，服务重启后需重新开始，已经保存的账号凭证保留。

## 本机调用

在项目根目录启动：`docker compose up -d server`。开发容器启动时编译 `/workspace/cmd/sparkpilot`，代码修改后用 `docker compose restart server` 重新编译加载。

```powershell
$base = 'http://127.0.0.1:6010/api/v1/douyin/login-sessions'
$login = Invoke-RestMethod $base -Method Post
$id = $login.id
Invoke-RestMethod "$base/$id"
# 浏览器打开以下 remote_url，操作的是开发容器的登录会话。
$login.remote_url
```

| 方法与路径（相对于上述 base） | 用途 |
|---|---|
| POST 空路径 | 创建会话 |
| GET /current | 恢复当前平台账号尚未完成的会话 |
| GET /{id} | 查询状态、账号、二维码版本和提示 |
| GET /{id}/qr | 当前二维码 PNG，禁止缓存 |
| GET /{id}/qr-link | 当前二维码原始链接、App唤起链接及二维码版本 |
| POST /{id}/actions | 提交操作 |

操作 JSON：

```json
{"kind":"choose_sms"}
{"kind":"submit_sms","code":"用户输入的验证码"}
{"kind":"resend_sms"}
{"kind":"cancel"}
```

每次请求只能发送其中一个 JSON 对象。`choose_sms` 会触发网站的短信验证选项，是否立即发送由网页决定；程序不会自行选择或自动重发。提交验证码要求6位数字。

```powershell
Invoke-RestMethod "$base/$id/actions" -Method Post -ContentType 'application/json' -Body '{"kind":"cancel"}'
```

登录会话按需使用宿主机6080和6081两个入口，实际地址由会话的 `remote_url` 返回；每次会话使用新的VNC密码并放在URL片段中。开发共享桌面仍为 `http://127.0.0.1:6078/vnc.html?autoconnect=true&resize=scale`，不再承载业务登录会话。
手动测试容器地址：`http://127.0.0.1:6079/vnc.html?autoconnect=true&resize=scale`，不会被本模块操控。

## 凭证与账号隔离

已验证的账号、归属关系、管理顺序和凭证保存在 SQLite `/data/app.sqlite`。旧的 `/data/accounts/*.json` 已导入数据库并作为迁移备份保留，不再作为运行时数据源。
最新成功登录的凭证原子替换到 `/login-state/storage-state.json`，测试容器只读挂载。执行 `docker compose restart browser-test` 才加载最新快照，当前手动会话不会突然换号。
恢复失败、取消、账号不一致不会发布新的共享凭证。共享快照仅表示当前本机选中的账号，不是未来多用户服务共用凭证的设计。

当前 API 仍限制本机Host和Origin。业务登录noVNC端口为了局域网手机测试映射到宿主机，并为每次会话生成独立VNC密码；这仍不是公网入口。正式公网部署必须增加HTTPS反向代理和基于平台会话的远程入口鉴权。二维码链接和远程URL含短期敏感信息，不应写入普通日志或长期缓存。

## 已完成与待真人确认

已验证：Go编译、状态机/存储/域名检查、两会话容量、同用户恢复、二维码出现后开始的五分钟总租约、Docker内两个独立Xvfb/VNC/noVNC进程同时启动和清理、Chromium在独立显示环境内直接打开聊天页并取得二维码，以及受信原始地址到两种App Scheme的编码。原始HTTPS链接在手机和平板实测会停留于 `api.amemv.com` 扫码提示页；新的Scheme是否能拉起抖音App仍需真机操作确认。
尚需真人完成一次新的聊天页手机Scheme唤端或扫码流程，并检查账号识别及凭证恢复。
内部 IM 字段和弹窗 DOM 不是稳定公开接口；网站升级后集中修改 `adapters/browser`。

参考旧仓库提交 `4d73385c6b233581d649e7c36f686bf006f7e2e3` 中的登录会话、二维码、短信和凭证保存流程；本模块重新实现为分层结构，没有复制旧项目的主页身份解析、账号归属转移或其他业务逻辑。
