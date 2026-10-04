# 前后端接口契约

前后端共同使用的 HTTP 接口统一维护在根目录 `contracts/openapi/`。后端路由或响应结构变化时，应在同一次修改中更新对应 OpenAPI 文件；正式前端也以这里的契约为准。

当前契约：

- [contracts/openapi/sparkpilot.yaml](../../contracts/openapi/sparkpilot.yaml)：平台认证、抖音账号、抖音登录、套餐、任务队列、自动化运行、错误截图以及管理员全局查询、账号禁用和审计接口。
- [运行记录与管理员协助](运行记录与管理员协助.md)：记录筛选、跨页汇总、最终处理路径、对象分页、管理员协助设置以及网页合并部署的口径说明。

正式前端在 `web/app`，通过 `npm run api:types` 从OpenAPI生成TypeScript类型；不要手动修改生成文件。

内部浏览器接口、Cookie、storage state 和抖音网页内部 SDK 数据不属于公开前后端契约，不写入此目录。
