# LIfeCommerce

一个 Go 电商交易后端，覆盖认证、商品、购物车、优惠券、订单、支付六条主链路。  
围绕真实交易场景实现了：并发扣库存防超卖、订单幂等、缓存一致性、令牌撤销与轮换、支付回调去重以及迟到支付自动退款。

## 技术栈

| 层 | 选型 |
|---|---|
| 语言 | Go 1.27 |
| Web | Gin v1.12 |
| 数据库 | MySQL 8（GORM v1.31） |
| 缓存 | Redis 7（go-redis v9） |
| 认证 | JWT HS256：access 15min / refresh 7d，白名单 + 黑名单 + 一次性旋转；bcrypt |
| 配置 | 环境变量（可参考 `.env.example`） |
| 迁移 | 版本化 SQL（`migrations/`，up/down 分离） |
| 测试 | Go testing + miniredis + `-race`；GitHub Actions CI |
| 部署 | Dockerfile + docker compose（MySQL / Redis / app） |

## 功能

- **认证与用户**：注册、登录、当前用户、刷新令牌（旋转）、注销（access 立即失效）、RBAC（user / admin）
- **商品**：分类、分页 / 筛选 / 关键字 / 排序、后台增删改；详情缓存 + 空值哨兵 + singleflight + TTL 抖动，列表缓存 + 版本号失效
- **购物车**：Redis Hash 存储，加购 / 改量 / 删除 / 清空，实时校验上架状态与库存
- **优惠券**：后台发券、用户领券、我的券、下单核销、取消退券；发放名额条件更新防超发
- **订单**：事务内条件扣库存、商品价格快照、状态机、`Idempotency-Key` 幂等、超时自动关单回补库存与退券
- **支付**：`Provider` 接口 + Mock 渠道（HMAC-SHA256 验签）、`payment_events` 回调去重、退款、迟到支付自动退款
- **通用**：统一响应体、Auth / RBAC / 限流中间件、`/healthz` 健康检查、优雅关闭

## 架构

```mermaid
flowchart LR
    C[Client] -->|HTTP| G[Gin Engine]
    G --> M[Middleware<br/>Auth / RBAC / RateLimit]
    M --> H[Handlers]
    H --> S[Services]
    S --> R[Repositories]
    R --> DB[(MySQL 8)]
    S --> CA[(Redis 7<br/>缓存 / 购物车 / 令牌 / 限流)]
    S --> P[Payment Provider<br/>Mock]
    SW[Sweeper 30s] --> S
```

分层规则：handler 负责参数绑定与响应，service 承载业务逻辑、事务与缓存编排，repository 负责数据访问。
跨模块通过窄接口（`StockRepository`、`CouponService`、`OrderGateway`、`PaymentRefunder`）解耦，避免包循环依赖。

## 快速开始

### 方式一：Docker Compose

```bash
cp .env.example .env
docker compose up -d --build
docker compose logs -f app
curl http://localhost:8080/healthz
```

首次启动时，MySQL 容器会按顺序自动执行挂载的 `migrations/0001–0005` 的 `*.up.sql` 脚本。
初始化脚本只在**空数据卷**时执行一次；如果已有旧数据卷，可执行 `make migrate` 手动补跑迁移。

### 方式二：本地运行

前置：Go 1.27+、MySQL 8、Redis 7。

```bash
# 1. 建库并按顺序执行迁移
mysql -h127.0.0.1 -uroot -p -e "CREATE DATABASE IF NOT EXISTS shop_go DEFAULT CHARSET utf8mb4;"
for f in migrations/*.up.sql; do
  mysql -h127.0.0.1 -ushop -pshop shop_go < "$f"
done

# 2. 配置环境变量
export DB_DSN='shop:shop@tcp(127.0.0.1:3306)/shop_go?charset=utf8mb4&parseTime=True&loc=Local'
export REDIS_ADDR='127.0.0.1:6379'
export JWT_SECRET='dev-secret-change-me'

# 3. 启动
go run ./cmd/api
```

健康检查：`curl http://127.0.0.1:8080/healthz`

### 主要环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `HTTP_ADDR` | `:8080` | HTTP 监听地址 |
| `DB_DSN` | `root:root@tcp(127.0.0.1:3306)/app?...` | MySQL DSN |
| `REDIS_ADDR` | `127.0.0.1:6379` | Redis 地址 |
| `JWT_SECRET` | `dev-secret-change-me` | JWT 与 Mock 回调签名密钥 |
| `ACCESS_TTL` | `15m` | access token 有效期 |
| `REFRESH_TTL` | `168h` | refresh token 有效期 |
| `LOGIN_RATE_LIMIT` | `20` | 认证接口每分钟每 IP 限流次数 |

## 接口一览

统一响应：`{"code":0,"message":"ok","data":...}`。登录接口返回 `access_token` 与 `refresh_token`，受保护接口通过 `Authorization: Bearer <access_token>` 访问。

| 模块 | 接口 |
|---|---|
| 认证 | `POST /api/v1/auth/register` `POST /api/v1/auth/login` `POST /api/v1/auth/refresh` `POST /api/v1/auth/logout` `GET /api/v1/users/me` |
| 商品 | `GET /api/v1/categories` `GET /api/v1/products` `GET /api/v1/products/:id` |
| 购物车 | `GET /api/v1/cart` `POST /api/v1/cart/items` `PUT /api/v1/cart/items/:productID` `DELETE /api/v1/cart/items/:productID` `DELETE /api/v1/cart` |
| 优惠券 | `POST /api/v1/coupons/:code/claim` `GET /api/v1/coupons/mine` |
| 订单 | `POST /api/v1/orders` `GET /api/v1/orders` `GET /api/v1/orders/:orderNo` `POST /api/v1/orders/:orderNo/cancel` |
| 支付 | `POST /api/v1/orders/:orderNo/payment` `POST /api/v1/payments/callback/:provider` `GET /api/v1/payments/:paymentNo` |
| 管理端 | `/api/v1/admin/categories`、`/api/v1/admin/products`、`POST /api/v1/admin/coupons`、`PUT /api/v1/admin/orders/:orderNo/status` |

## 目录结构

```
cmd/api/          启动入口（配置、启动、优雅退出）
internal/
  app/            依赖装配 + 路由注册 + 后台关单任务
  user/           认证与用户
  product/        分类、商品、缓存、库存
  cart/           Redis 购物车
  coupon/         优惠券
  order/          订单、状态机、超时关单
  payment/        支付单、Provider、回调与退款
pkg/
  cache config database jwt logger middleware response
migrations/       MySQL 迁移 SQL（0001–0005）
.github/          GitHub Actions CI
```

## 关键设计

1. **防超卖**：扣库存使用条件更新 `UPDATE products SET stock = stock - ? WHERE id = ? AND status = 1 AND stock >= ?`，通过 `RowsAffected` 判断是否成功；多商品按 `product_id` 升序扣减，避免并发死锁。
2. **幂等下单**：客户端通过 `Idempotency-Key` 请求头传幂等键；`orders(user_id, idempotency_key)` 唯一索引持久化保证幂等。并发重复请求只有一个成功，冲突方事务回滚后回读已有订单返回。
3. **订单状态机**：`pending_payment → paid → shipped → completed`，取消分支为 `pending_payment → cancelled` 与 `paid → cancelled → refunded`；所有状态变更都是带前置状态的条件更新。
4. **超时关单**：后台每 30s 扫描 `status = pending_payment AND expires_at < now` 的订单，在同一事务内关单、回补库存、退回优惠券。
5. **支付回调**：HMAC-SHA256 验签 → `payment_events(provider, event_id)` 唯一索引去重 → 更新支付单 → 推进订单，全部在同一事务内。迟到支付（订单已取消后回调到达）保留事件与收款记录，事务提交后自动退款并标记 `refunded`，重复回调可重试补偿。
6. **缓存设计**：详情缓存 cache-aside + 空值哨兵 + singleflight + TTL 抖动；列表缓存只缓存白名单查询（无 keyword、前 5 页、默认 page_size），使用版本号 key 实现整体失效；商品/库存变更后主动清理详情缓存并递增列表版本号。
7. **令牌与限流**：refresh token 存 Redis 白名单，刷新时 `GETDEL` 原子消费并旋转；logout 将 access jti 写入黑名单（TTL 为剩余有效期）；限流使用 Lua 脚本原子执行 `INCR + PEXPIRE`，超限返回 429 与 `Retry-After`。

## 测试

```bash
make test        # 单元测试（不依赖外部服务）
make test-race   # 竞态检测
make vet         # 静态检查
```

- 业务单测使用 fake repository / fake cache
- `pkg/cache`、`pkg/jwt`、`pkg/middleware` 使用 miniredis 验证真实 Redis 命令与 Lua 脚本
- 覆盖：认证轮换与注销、缓存命中/哨兵/失效、并发防超卖、幂等下单、支付回调验签与去重、迟到退款、并发 refresh、限流
- GitHub Actions 在 push / PR 时执行 gofmt、build、vet、`go test -race`

## 可扩展方向

- 用消息队列 / 延迟消息替代进程内 sweeper 与同步退款补偿，配合 outbox 和对账任务
- 接入真实支付渠道（微信支付 / 支付宝 / Stripe）与退款 API
- 商品缓存升级为逻辑过期或多级缓存（本地 + Redis）
- 订单号发号器、读写分离与分库分表
- Prometheus 指标 + OpenTelemetry 链路追踪

## 致谢

部分设计思路参考开源项目 [quangdangfit/goshop](https://github.com/quangdangfit/goshop)（MIT License），项目代码与实现独立完成。
