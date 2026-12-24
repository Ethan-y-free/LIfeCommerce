# shop-go

一个用 Go 手写的电商后端项目：Gin + GORM + MySQL 8 + Redis 7。  
覆盖用户、商品、购物车、优惠券、订单、支付六个模块，重点实现缓存、高并发下单、幂等、状态机、支付回调与限流等后端核心场景。

## 功能模块

| 模块 | 内容 |
|---|---|
| user | 注册 / 登录 / 当前用户；JWT access + refresh 双令牌、refresh 旋转、logout 黑名单 |
| product | 分类与商品 CRUD；Redis 详情缓存（空值哨兵 / TTL 抖动 / singleflight）、列表版本号缓存、库存条件扣减 |
| cart | 基于 Redis Hash 的购物车（`cart:{userID}`），实时价格/库存校验，7 天滑动过期 |
| coupon | 满减 / 折扣券模板、领券、我的券；下单事务内核销、取消退券；防重复领取与超发 |
| order | 下单事务、按 `product_id` 升序扣库存防死锁、MySQL 唯一索引幂等、订单状态机、取消/退款、超时关单任务 |
| payment | 支付单创建、Mock 渠道 HMAC 回调验签、`payment_events` 回调去重、退款、迟到支付自动退款补偿 |

通用能力：统一响应体、Auth / RequireRole 中间件、Redis Lua 原子限流（register / login / refresh）、`/healthz` 健康检查、优雅关闭。

## 技术栈

- Go 1.27
- Gin
- GORM + MySQL 8
- Redis 7（go-redis v9）
- JWT（`golang-jwt/jwt/v5`）、bcrypt
- 测试：标准 `testing` + `miniredis` + `-race`

## 目录结构

```
.
├── cmd/api/              # 程序入口
├── internal/
│   ├── app/              # 依赖装配、路由注册、后台关单任务
│   ├── user/             # 用户与认证
│   ├── product/          # 分类、商品、缓存、库存
│   ├── cart/             # Redis 购物车
│   ├── coupon/           # 优惠券
│   ├── order/            # 订单与状态机
│   └── payment/          # 支付与回调
├── migrations/           # MySQL 迁移 SQL（0001–0005，up/down）
├── pkg/
│   ├── cache/            # Redis 封装（String / Hash / Lua 原子操作）
│   ├── config/           # 环境变量配置
│   ├── database/         # MySQL 连接池
│   ├── jwt/              # 双令牌管理
│   ├── logger/           # slog 封装
│   ├── middleware/       # Auth / RBAC / RateLimit
│   └── response/         # 统一响应
├── Dockerfile
├── docker-compose.yml
├── Makefile
└── .env.example
```

## 快速开始

### 1. 本地运行

依赖：Go 1.27+、MySQL 8、Redis 7。

```bash
# 1) 创建数据库并执行迁移（按编号顺序只执行 up.sql）
mysql -h127.0.0.1 -uroot -p -e "CREATE DATABASE IF NOT EXISTS shop_go DEFAULT CHARSET utf8mb4;"
for f in migrations/*.up.sql; do
  mysql -h127.0.0.1 -ushop -pshop shop_go < "$f"
done

# 2) 配置环境变量（默认值见 .env.example）
export DB_DSN='shop:shop@tcp(127.0.0.1:3306)/shop_go?charset=utf8mb4&parseTime=True&loc=Local'
export REDIS_ADDR='127.0.0.1:6379'
export JWT_SECRET='dev-secret-change-me'

# 3) 启动
go run ./cmd/api
```

健康检查：`curl http://127.0.0.1:8080/healthz`

### 2. Docker Compose

```bash
cp .env.example .env
docker compose up --build -d
curl http://127.0.0.1:8080/healthz
```

`docker-compose.yml` 会启动 MySQL 8（自动执行 `migrations/*.up.sql`）、Redis 7 和应用，app 等待两个依赖健康后启动。

### 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `ENV` | `local` | 日志格式：local 文本 / 其他 JSON |
| `HTTP_ADDR` | `:8080` | HTTP 监听地址 |
| `DB_DSN` | `root:root@tcp(127.0.0.1:3306)/app?...` | MySQL DSN |
| `REDIS_ADDR` | `127.0.0.1:6379` | Redis 地址 |
| `REDIS_PASSWORD` | 空 | Redis 密码 |
| `REDIS_DB` | `0` | Redis DB |
| `JWT_SECRET` | `dev-secret-change-me` | JWT 与 Mock 支付回调签名密钥 |
| `ACCESS_TTL` | `15m` | access token 有效期 |
| `REFRESH_TTL` | `168h` | refresh token 有效期（7 天） |
| `LOGIN_RATE_LIMIT` | `20` | register / login / refresh 每分钟每 IP 限流次数 |

## API 一览

### 公开接口

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/auth/register` | 注册（返回 access + refresh） |
| POST | `/api/v1/auth/login` | 登录 |
| POST | `/api/v1/auth/refresh` | 刷新令牌（refresh 旋转） |
| GET | `/api/v1/categories` | 分类列表 |
| GET | `/api/v1/products` | 商品列表（`page` / `page_size` / `category_id` / `keyword` / `sort`） |
| GET | `/api/v1/products/:id` | 商品详情 |
| POST | `/api/v1/payments/callback/:provider` | 支付渠道回调（HMAC 验签） |

### 登录用户接口（`Authorization: Bearer <access_token>`）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/users/me` | 当前用户 |
| POST | `/api/v1/auth/logout` | 登出（撤销 access + refresh） |
| GET | `/api/v1/cart` | 查看购物车 |
| POST | `/api/v1/cart/items` | 加购 |
| PUT | `/api/v1/cart/items/:productID` | 修改数量（0 为删除） |
| DELETE | `/api/v1/cart/items/:productID` | 移除商品 |
| DELETE | `/api/v1/cart` | 清空购物车 |
| POST | `/api/v1/coupons/:code/claim` | 领券 |
| GET | `/api/v1/coupons/mine` | 我的优惠券 |
| POST | `/api/v1/orders` | 创建订单（支持 `Idempotency-Key` 请求头） |
| GET | `/api/v1/orders` | 我的订单列表 |
| GET | `/api/v1/orders/:orderNo` | 订单详情 |
| POST | `/api/v1/orders/:orderNo/cancel` | 取消待支付订单 |
| POST | `/api/v1/orders/:orderNo/payment` | 创建支付单 |
| GET | `/api/v1/payments/:paymentNo` | 查询支付单 |

### 管理员接口（需要 `admin` 角色）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST / PUT / DELETE | `/api/v1/admin/categories[/:id]` | 分类管理 |
| POST / PUT / DELETE | `/api/v1/admin/products[/:id]` | 商品管理 |
| POST | `/api/v1/admin/coupons` | 创建优惠券 |
| PUT | `/api/v1/admin/orders/:orderNo/status` | 推进订单状态（发货 / 完成 / 取消退款） |

## 关键设计

### 商品缓存

- 详情 key：`product:detail:{id}`，TTL 300s + 随机 0~60s 抖动
- 空值哨兵：不存在或下架写入 `__nil__`，TTL 60s，防穿透
- `singleflight` 合并同 key 回源，防击穿
- 列表缓存 key：`product:list:v{version}:p{page}:s{size}:c{cat}:{sort}`，只缓存无 keyword、前 5 页、默认 20 条；写操作 `INCR product:list:version` 让旧列表逻辑失效
- 缓存故障（GET/SET/DEL/INCR）只记日志，降级查 MySQL

### 下单与防超卖

- 扣库存使用条件更新：`UPDATE products SET stock = stock - ? WHERE id = ? AND status = 1 AND stock >= ?`
- 多商品按 `product_id` 升序扣减，避免死锁
- 扣库存 → 核销券 → 创建订单与明细快照，全部在同一 MySQL 事务
- 幂等：`orders(user_id, idempotency_key)` 唯一索引；并发重复请求只有一个成功，另一个事务回滚后回读已有订单
- 订单状态机全部使用条件更新 `WHERE order_no = ? AND status = ?`

### 支付回调

- 回调签名：HMAC-SHA256(secret, raw body)，`X-Pay-Signature` 请求头，常量时间比较
- `payment_events(provider, event_id)` 唯一索引去重，重复回调幂等
- 成功后同事务：支付单 `pending → paid`，订单 `pending_payment → paid`
- 迟到支付（订单已取消后才收到成功回调）：保留事件与收款记录，订单保持 cancelled，事务提交后调用渠道退款并置支付单 `refunded`；退款失败由重复回调重试补偿

### 认证与限流

- access token 15m，无状态；logout 将 jti 写入黑名单，TTL = 剩余有效期
- refresh token 7d，jti 写 Redis 白名单；刷新时用 `GETDEL` 原子消费并旋转，并发刷新只有一个成功
- 限流：Lua 脚本原子执行 `INCR + PEXPIRE`，key `rate:{scope}:{ip}`，超限返回 429 + `Retry-After`；Redis 故障时放行（fail-open）

## 测试

```bash
make test        # go test ./... -count=1
make test-race   # go test -race ./... -count=1
make vet         # go vet ./...
```

- 单元测试使用 fake repository / fake cache，不依赖 MySQL 与 Redis
- `pkg/cache`、`pkg/jwt`、`pkg/middleware` 使用 `miniredis` 测试真实 Redis 命令与 Lua 脚本
- 排序、并发防超卖、幂等下单、支付回调验签/去重、迟到退款、并发 refresh、限流均已有单测或端到端验证

## 已知限制

- 支付为 Mock 渠道，未接入真实微信/支付宝
- 迟到退款失败后的补偿依赖渠道重复回调；生产建议增加对账任务扫描「支付单 paid 且订单 cancelled」的记录
- 后台超时关单任务为单实例轮询；多实例部署可加分布式锁
- 未实现改密码接口（`jwt.RevokeAllForUser` 已预留全局撤销能力）
