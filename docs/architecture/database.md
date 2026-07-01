# Базы данных

## Принципы

| Правило | Детали |
|---------|--------|
| Database per service | Изоляция; нет cross-DB JOIN |
| UUID v7 / v4 | Первичные ключи — `UUID` |
| Timestamps | `TIMESTAMPTZ`, always UTC |
| Money | `BIGINT` минорные единицы + `CHAR(3)` currency |
| Soft delete | `deleted_at TIMESTAMPTZ` где нужна история |
| Migrations | golang-migrate, файлы в `services/<name>/migrations/` |

## Инстансы PostgreSQL (dev)

Один PostgreSQL-контейнер, отдельные базы:

| Database | Service |
|----------|---------|
| `fiscus_auth` | auth-service |
| `fiscus_user` | user-service |
| `fiscus_ledger` | ledger-service |
| `fiscus_budget` | budget-service |
| `fiscus_analytics` | analytics-service |
| `fiscus_notify` | notification-service |

Production: отдельные инстансы или managed RDS per service.

---

## ER-диаграмма (логическая, cross-service)

```mermaid
erDiagram
    AUTH_USER ||--o{ REFRESH_TOKEN : has
    PROFILE ||--|| AUTH_USER : "same user_id"
    ACCOUNT ||--o{ TRANSACTION : contains
    CATEGORY ||--o{ TRANSACTION : tags
    CATEGORY ||--o{ BUDGET : limits
    BUDGET ||--o{ BUDGET_PERIOD : tracks
    BUDGET ||--o{ NOTIFICATION : triggers

    AUTH_USER {
        uuid id PK
        string email
        string password_hash
    }
    PROFILE {
        uuid user_id PK
        string display_name
        string default_currency
    }
    ACCOUNT {
        uuid id PK
        uuid user_id
        string type
        bigint current_balance
    }
    TRANSACTION {
        uuid id PK
        uuid account_id FK
        uuid category_id FK
        bigint amount
    }
    BUDGET {
        uuid id PK
        uuid category_id
        bigint amount_limit
    }
```

Связи между сервисами — **логические** (по `user_id`, `category_id`), не FK между базами.

---

## auth_db

Файл: [`schemas/auth.sql`](schemas/auth.sql)

| Таблица | Назначение |
|---------|------------|
| `users` | Credentials |
| `refresh_tokens` | Refresh token rotation |
| `outbox` | Transactional outbox |
| `processed_events` | — (только consumers) |

---

## user_db

Файл: [`schemas/user.sql`](schemas/user.sql)

| Таблица | Назначение |
|---------|------------|
| `profiles` | Профиль пользователя |
| `user_settings` | Настройки UI/уведомлений |
| `processed_events` | Идемпотентность consumer |

---

## ledger_db

Файл: [`schemas/ledger.sql`](schemas/ledger.sql)

| Таблица | Назначение |
|---------|------------|
| `accounts` | Финансовые счета |
| `categories` | Категории доходов/расходов |
| `transactions` | Операции |
| `outbox` | Transactional outbox |
| `processed_events` | Идемпотентность consumer |

### Индексы (критичные)

```sql
-- Список транзакций пользователя за период (главный экран)
CREATE INDEX idx_transactions_user_date
    ON transactions (user_id, transaction_date DESC)
    WHERE deleted_at IS NULL;

-- Баланс и фильтр по счёту
CREATE INDEX idx_transactions_account
    ON transactions (account_id)
    WHERE deleted_at IS NULL;

-- Категории пользователя
CREATE INDEX idx_categories_user
    ON categories (user_id)
    WHERE deleted_at IS NULL;
```

---

## budget_db

Файл: [`schemas/budget.sql`](schemas/budget.sql)

| Таблица | Назначение |
|---------|------------|
| `budgets` | Правила бюджетирования |
| `budget_periods` | Факт по периодам |
| `budget_threshold_log` | Защита от повторных threshold-событий |
| `outbox` | Transactional outbox |
| `processed_events` | Идемпотентность consumer |

---

## analytics_db

Файл: [`schemas/analytics.sql`](schemas/analytics.sql)

| Таблица | Назначение |
|---------|------------|
| `monthly_summaries` | Доход/расход по месяцам |
| `category_spending` | Агрегат по категориям |
| `account_balance_snapshots` | Daily balance history |
| `processed_events` | Идемпотентность consumer |

Read models **пересчитываются** из Kafka; таблицы — materialized state.

---

## notify_db

Файл: [`schemas/notify.sql`](schemas/notify.sql)

| Таблица | Назначение |
|---------|------------|
| `notifications` | In-app уведомления |
| `notification_preferences` | Каналы доставки |
| `delivery_log` | Audit email/push |
| `processed_events` | Идемпотентность consumer |

---

## Redis

| Key pattern | Service | TTL | Назначение |
|-------------|---------|-----|------------|
| `auth:blacklist:{jti}` | auth | до exp JWT | Revoked access tokens |
| `auth:login_attempts:{email}` | auth | 15m | Brute-force protection |
| `gw:ratelimit:{ip}` | gateway | 1m | Rate limit |
| `gw:ratelimit:user:{user_id}` | gateway | 1m | Per-user limit |
| `analytics:dashboard:{user_id}` | analytics | 60s | Dashboard cache |

---

## Миграции

Каждый сервис:

```
services/ledger-service/
├── migrations/
│   ├── 000001_init.up.sql
│   └── 000001_init.down.sql
```

Команда (пример):

```bash
migrate -path ./migrations -database "$DATABASE_URL" up
```

SQL-файлы в `docs/architecture/schemas/` — **референс-схемы** для документации; при реализации копируются в migrations сервисов.
