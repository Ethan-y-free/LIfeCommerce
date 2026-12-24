CREATE TABLE IF NOT EXISTS payments (
    id           BIGINT      NOT NULL AUTO_INCREMENT,
    payment_no   VARCHAR(40) NOT NULL,
    order_no     VARCHAR(32) NOT NULL,
    provider     VARCHAR(16) NOT NULL,
    amount_cents BIGINT      NOT NULL,
    status       VARCHAR(16) NOT NULL,
    paid_at      DATETIME(3) NULL,
    refunded_at  DATETIME(3) NULL,
    created_at   DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at   DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uk_payments_payment_no (payment_no),
    UNIQUE KEY uk_payments_order_no (order_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS payment_events (
    id         BIGINT      NOT NULL AUTO_INCREMENT,
    provider   VARCHAR(16) NOT NULL,
    event_id   VARCHAR(64) NOT NULL,
    order_no   VARCHAR(32) NOT NULL,
    payload    TEXT        NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uk_provider_event (provider, event_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
