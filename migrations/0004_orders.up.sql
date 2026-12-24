CREATE TABLE IF NOT EXISTS orders (
    id                 BIGINT       NOT NULL AUTO_INCREMENT,
    order_no           VARCHAR(32)  NOT NULL,
    user_id            BIGINT       NOT NULL,
    status             VARCHAR(24)  NOT NULL,
    total_amount_cents BIGINT       NOT NULL,
    discount_cents     BIGINT       NOT NULL DEFAULT 0,
    pay_amount_cents   BIGINT       NOT NULL,
    coupon_id          BIGINT       NULL,
    remark             VARCHAR(255) NOT NULL DEFAULT '',
    idempotency_key    VARCHAR(64)  NULL,
    expires_at         DATETIME(3)  NOT NULL,
    paid_at            DATETIME(3)  NULL,
    cancelled_at       DATETIME(3)  NULL,
    created_at         DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at         DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uk_orders_order_no (order_no),
    UNIQUE KEY uk_orders_user_idem (user_id, idempotency_key),
    KEY idx_orders_user_status (user_id, status),
    KEY idx_orders_status_expires (status, expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS order_items (
    id           BIGINT       NOT NULL AUTO_INCREMENT,
    order_id     BIGINT       NOT NULL,
    product_id   BIGINT       NOT NULL,
    product_name VARCHAR(128) NOT NULL,
    price_cents  BIGINT       NOT NULL,
    quantity     INT          NOT NULL,
    amount_cents BIGINT       NOT NULL,
    PRIMARY KEY (id),
    KEY idx_order_items_order (order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
