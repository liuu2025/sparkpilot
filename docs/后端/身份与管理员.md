# 平台身份与唯一管理员

平台身份属于 `internal/modules/identity`。微信公众号验证码中枢由 `adapters/hub` 调用；浏览器只访问 Sparkpilot，通信密钥只从后端环境读取。中枢返回的 `openid` 只作为外部身份 subject 进入应用层，不返回前端，也不进入运行日志。

## 环境规则

- 开发和正式环境都不创建默认账号，也不提供账号密码登录。
- 正式库中第一个完成外部身份验证并注册的平台账号，在同一个 SQLite 事务中成为唯一管理员。
- `identity_bootstrap` 永久记录初始化已经完成。即使管理员以后不可用，也不会把后续注册者自动提升为管理员。
- 数据库唯一索引保证任何时刻最多存在一个 `role=admin` 的平台账号。

正式登录/注册使用以下两步接口：

1. `POST /api/v1/auth/wechat/attempts` 创建 5 分钟有效的 6 位验证码；
2. 前端每 1.5 秒请求 `GET /api/v1/auth/wechat/attempts/{id}`，验证完成后后端创建或恢复平台账号，并设置 HttpOnly Cookie。

本地尝试使用 256 位随机 ID 和独立随机 `extra` 绑定中枢请求。只有中枢返回的 `extra` 完全一致才接受验证结果。数据库为兼容管理员查询和历史审计仍保存内部账号编号，但普通用户接口和界面不返回或展示该编号。用户身份和登录以微信公众号 `openid` 映射为准。

除网页弹码并轮询外，还支持用户先在公众号回复“验证码”取得6位一次性通行码，再调用 `POST /api/v1/auth/wechat/code-login` 核销。两条路径都进入相同的外部身份注册、生命周期和会话逻辑。

## 退出与账号注销

- 退出登录只撤销当前会话，不改变抖音号、设置和套餐。
- 注销账号必须先用 `purpose=cancel_account` 完成一次新的微信验证。
- 注销会撤销全部平台会话、释放抖音号、清除凭证和当前设置、关闭自动发送、取消排队任务并终止当前套餐。
- 正在发送的任务处理完当前对象后停止剩余对象。
- 平台账号、openid 映射、运行历史、额度历史和管理员审计保留。
- 同一 openid 再次注册时复用原平台账号编号，但 `lifecycle_no` 加一；不会恢复旧抖音号、凭证、设置或套餐。
- 唯一管理员不能注销，必须先用服务器命令转移管理员身份。

每次抖音号绑定都有独立 `douyin_binding_id`。普通用户只能查看当前平台注册生命周期内、当前仍由自己管理的抖音号记录；同一生命周期解绑后再绑定可以重新查看自己的旧周期，注销前或其他所有者的周期不可见。管理员可以查看完整绑定时间线。

## 管理员恢复

管理员无法通过公众号登录时，在服务器容器内生成单次恢复链接：

```bash
docker exec sparkpilot-server /data/bin/sparkpilot admin recovery-session
```

默认链接有效 10 分钟。可在 1 到 30 分钟内调整，并可覆盖后端公开地址：

```bash
docker exec sparkpilot-server /data/bin/sparkpilot admin recovery-session \
  --ttl 15m --base-url https://api.example.com
```

恢复令牌只以 SHA-256 哈希形式保存。成功兑换后立即标记为已使用并建立 24 小时管理员会话；再次访问同一链接会失败。新建恢复链接会使以前尚未使用的恢复链接失效。生成和兑换都会写入管理员审计记录。

## 管理员转移

原微信身份永久不可用时，先让新的微信身份完成普通平台注册，再在服务器执行：

```bash
docker exec sparkpilot-server /data/bin/sparkpilot admin transfer --to-account 目标平台账号
```

目标必须是有效且已经过外部身份验证的平台账号。转移会在一个事务中完成以下操作：

1. 原管理员降为普通用户；
2. 目标账号成为唯一管理员；
3. 更新永久初始化记录；
4. 撤销双方已有平台会话和全部恢复令牌；
5. 写入管理员审计记录。

服务器进程每次鉴权都会从持久化会话重新读取当前角色，因此转移和撤销不需要重启服务即可生效。

## 部署变量

- `SPARKPILOT_BACKEND_PUBLIC_URL`：恢复命令生成链接时使用的后端公开根地址。
- `SPARKPILOT_PUBLIC_APP_URL`：恢复链接兑换成功后的前端跳转地址。
- `SPARKPILOT_VERIFICATION_HUB_URL`：验证码中枢根地址，默认 `https://hub.example.test`。
- `SPARKPILOT_VERIFICATION_HUB_PROJECT`：项目英文代号，当前为 `sparkpilot`。
- `SPARKPILOT_VERIFICATION_HUB_KEY`：中枢通信密钥，必须通过部署环境或项目根目录下被忽略的 `.env` 注入。
