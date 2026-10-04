# Sparkpilot 正式前端

Vue 3 + TypeScript + Vite。手机卡片、电脑精简表格，共用同一套接口与业务状态。

## 开发与构建

```powershell
cd web/app
npm ci
npm run dev
npm run build
```

- 开发入口：`http://127.0.0.1:6020`，`/api` 同源代理到 Docker 后端6010。
- 构建产物：`web/app/dist`，当前 Compose 以只读目录挂载到后端 `/frontend`。
- 合并入口：`http://127.0.0.1:6010`，Go 同时提供网页和API，历史路由刷新有效。
- 部署时配置 `SPARKPILOT_WEB_DIR` 指向完整dist目录；前端构建完成后整体发布该目录。正式环境不需要运行Node/Vite。
- 当前保留本机访问限制。公开域名、反向代理、Cookie生产策略属于后续部署任务。
- 平台账号只通过微信公众号验证码登录，不提供本机开发账号或密码入口。

## 业务模块结构

```text
src/
  app/                       路由、布局与应用装配
  modules/
    identity/                微信登录、平台账号与注销
    douyin-account/          抖音号列表、扫码/免扫码/短信登录
    automation-settings/     消息、时间、开关、测试与凭证检查
    run-history/             记录查询、汇总、详情、对象分页
    scheduler/               当前任务与等待队列
    subscription/            套餐状态及领取
    admin/                   管理员查询、设置协助、发放与审计
  shared/                    请求、基础组件、通用组合函数和样式
```

模块使用 `domain` 存领域类型/纯规则，`application` 存用例状态与编排，`adapters` 负责HTTP；`pages/components`负责展示。简单查询页使用shared的资源用例，不为满足目录层数创建无职责空文件。禁止在组件中写裸HTTP请求或让shared承载管理员业务规则。

OpenAPI位于 `contracts/openapi/sparkpilot.yaml`，运行 `npm run api:types` 生成类型；不要手工编辑schema.d.ts。接口修改先同步契约与后端，再生成类型。中枢通信Key、openid、Cookie凭证不进入前端配置。

## 验证

```powershell
npm run lint
npm run typecheck
npm test
npm run test:ui
```

浏览器测试使用本机Chrome和Playwright WebKit，首次需要 `npx playwright install webkit`。测试启动前保持6020开发服务器运行。模拟接口测试覆盖长名称、分页、身份边界、运行状态，以及360/390/430/1365像素、320保底、横屏和平板。

真实环境验收工具仅本地保存；公开测试使用独立配置和合成资料。

真实手机软键盘、微信内置浏览器、抖音免扫码跳转以及真人公众号验证仍需真机验收。浏览器引擎/视口模拟不算真机测试。
