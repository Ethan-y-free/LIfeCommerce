CREATE TABLE IF NOT EXISTS coupons (
    id               BIGINT       NOT NULL AUTO_INCREMENT,
    code             VARCHAR(32)  NOT NULL,
    name             VARCHAR(64)  NOT NULL,
    type             VARCHAR(16)  NOT NULL,
    value            BIGINT       NOT NULL,
    min_amount_cents BIGINT       NOT NULL DEFAULT 0,
    total            INT          NOT NULL DEFAULT 0,
    used             INT          NOT NULL DEFAULT 0,
    per_user_limit   INT          NOT NULL DEFAULT 1,
    start_at         DATETIME(3)  NOT NULL,
    end_at           DATETIME(3)  NOT NULL,
    status           TINYINT      NOT NULL DEFAULT 1,
    created_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uk_coupons_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS user_coupons (
    id         BIGINT      NOT NULL AUTO_INCREMENT,
    user_id    BIGINT      NOT NULL,
    coupon_id  BIGINT      NOT NULL,
    status     VARCHAR(16) NOT NULL DEFAULT 'unused',
    used_at    DATETIME(3) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uk_user_coupon (user_id, coupon_id),
    KEY idx_user_coupons_user (user_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
