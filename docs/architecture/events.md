# Kafka — топики и события

## Топики

| Topic | Partitions | Key | Producers | Consumers |
|-------|------------|-----|-----------|-----------|
| `fiscus.auth.events` | 6 | `user_id` | auth-service | user-service |
| `fiscus.user.events` | 6 | `user_id` | user-service | notification-service |
| `fiscus.ledger.events` | 12 | `user_id` | ledger-service | budget, analytics, notification |
| `fiscus.budget.events` | 6 | `user_id` | budget-service | analytics, notification |

**Retention:** 7 дней (dev), 30 дней (prod).

**Partition key:** всегда `user_id` — гарантирует порядок событий одного пользователя в рамках партиции.

---

## Event Envelope

Все события оборачиваются в единый envelope. Shared-пакет: `pkg/events`.

```json
{
  "event_id": "550e8400-e29b-41d4-a716-446655440000",
  "event_type": "transaction.created",
  "schema_version": 1,
  "occurred_at": "2026-06-30T12:00:00Z",
  "producer": "ledger-service",
  "correlation_id": "660e8400-e29b-41d4-a716-446655440001",
  "user_id": "770e8400-e29b-41d4-a716-446655440002",
  "payload": { }
}
```

| Поле | Тип | Описание |
|------|-----|----------|
| `event_id` | UUID | Уникальный ID для идемпотентности |
| `event_type` | string | `domain.action` |
| `schema_version` | int | Версия payload-схемы |
| `occurred_at` | ISO8601 | Время события в домене |
| `producer` | string | Имя сервиса |
| `correlation_id` | UUID | Трейсинг цепочки |
| `user_id` | UUID | Владелец данных |
| `payload` | object | Тело события |

---

## Transactional Outbox

Каждый producer пишет событие в таблицу `outbox` в той же транзакции, что и бизнес-данные. Отдельный worker публикует в Kafka и помечает `published_at`.

```
BEGIN
  INSERT INTO transactions ...
  INSERT INTO outbox (event_id, event_type, payload, ...)
COMMIT
→ outbox-worker → Kafka → UPDATE outbox SET published_at = now()
```

Гарантия: at-least-once delivery. Consumers обязаны быть идемпотентными.

---

## Идемпотентность consumers

Таблица `processed_events`:

```sql
CREATE TABLE processed_events (
    event_id    UUID PRIMARY KEY,
    event_type  VARCHAR(100) NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

Обработка:

```
1. BEGIN
2. INSERT INTO processed_events (event_id) — ON CONFLICT DO NOTHING RETURNING event_id
3. Если conflict → COMMIT, skip (уже обработано)
4. Бизнес-логика
5. COMMIT
```

---

## Каталог событий

### fiscus.auth.events

#### user.registered `v1`

```json
{
  "event_type": "user.registered",
  "payload": {
    "user_id": "uuid",
    "email": "user@example.com"
  }
}
```

**Consumers:** user-service, ledger-service, analytics-service, notification-service

---

#### user.deleted `v1`

```json
{
  "event_type": "user.deleted",
  "payload": {
    "user_id": "uuid",
    "deleted_at": "2026-06-30T12:00:00Z"
  }
}
```

**Consumers:** user-service, ledger-service, budget-service, analytics-service

---

### fiscus.user.events

#### user.profile_updated `v1`

```json
{
  "event_type": "user.profile_updated",
  "payload": {
    "user_id": "uuid",
    "display_name": "Alex",
    "default_currency": "USD",
    "timezone": "Europe/Moscow"
  }
}
```

**Consumers:** analytics-service (опционально)

---

### fiscus.ledger.events

#### account.created `v1`

```json
{
  "event_type": "account.created",
  "payload": {
    "account_id": "uuid",
    "user_id": "uuid",
    "name": "Main Checking",
    "type": "checking",
    "currency": "USD",
    "initial_balance": 100000
  }
}
```

`initial_balance` — в минорных единицах (центы).

---

#### account.updated `v1`

```json
{
  "event_type": "account.updated",
  "payload": {
    "account_id": "uuid",
    "user_id": "uuid",
    "name": "Main Checking",
    "is_archived": false
  }
}
```

---

#### account.deleted `v1`

```json
{
  "event_type": "account.deleted",
  "payload": {
    "account_id": "uuid",
    "user_id": "uuid",
    "deleted_at": "2026-06-30T12:00:00Z"
  }
}
```

---

#### category.created `v1`

```json
{
  "event_type": "category.created",
  "payload": {
    "category_id": "uuid",
    "user_id": "uuid",
    "parent_id": null,
    "name": "Food",
    "type": "expense",
    "icon": "utensils",
    "color": "#FF5733",
    "is_system": true
  }
}
```

---

#### category.updated `v1`

```json
{
  "event_type": "category.updated",
  "payload": {
    "category_id": "uuid",
    "user_id": "uuid",
    "name": "Food & Dining",
    "icon": "utensils",
    "color": "#FF5733"
  }
}
```

---

#### category.deleted `v1`

```json
{
  "event_type": "category.deleted",
  "payload": {
    "category_id": "uuid",
    "user_id": "uuid"
  }
}
```

---

#### transaction.created `v1`

```json
{
  "event_type": "transaction.created",
  "payload": {
    "transaction_id": "uuid",
    "user_id": "uuid",
    "account_id": "uuid",
    "category_id": "uuid",
    "type": "expense",
    "amount": 4599,
    "currency": "USD",
    "description": "Grocery store",
    "transaction_date": "2026-06-30"
  }
}
```

| type | amount sign semantics |
|------|----------------------|
| expense | уменьшает баланс (кроме credit-счетов) |
| income | увеличивает баланс |
| transfer | см. transfer.completed |

---

#### transaction.updated `v1`

```json
{
  "event_type": "transaction.updated",
  "payload": {
    "transaction_id": "uuid",
    "user_id": "uuid",
    "account_id": "uuid",
    "category_id": "uuid",
    "type": "expense",
    "amount": 5000,
    "currency": "USD",
    "previous_amount": 4599,
    "previous_category_id": "uuid",
    "transaction_date": "2026-06-30"
  }
}
```

`previous_*` — для delta-пересчёта в budget-service.

---

#### transaction.deleted `v1`

```json
{
  "event_type": "transaction.deleted",
  "payload": {
    "transaction_id": "uuid",
    "user_id": "uuid",
    "account_id": "uuid",
    "category_id": "uuid",
    "type": "expense",
    "amount": 4599,
    "currency": "USD",
    "transaction_date": "2026-06-30"
  }
}
```

---

#### transfer.completed `v1`

```json
{
  "event_type": "transfer.completed",
  "payload": {
    "transfer_pair_id": "uuid",
    "user_id": "uuid",
    "from_account_id": "uuid",
    "to_account_id": "uuid",
    "amount": 10000,
    "currency": "USD",
    "from_transaction_id": "uuid",
    "to_transaction_id": "uuid",
    "transaction_date": "2026-06-30"
  }
}
```

---

### fiscus.budget.events

#### budget.created `v1`

```json
{
  "event_type": "budget.created",
  "payload": {
    "budget_id": "uuid",
    "user_id": "uuid",
    "category_id": "uuid",
    "name": "Food budget",
    "amount_limit": 50000,
    "currency": "USD",
    "period_type": "monthly",
    "alert_threshold_percent": 80
  }
}
```

---

#### budget.updated `v1`

```json
{
  "event_type": "budget.updated",
  "payload": {
    "budget_id": "uuid",
    "user_id": "uuid",
    "amount_limit": 60000,
    "alert_threshold_percent": 90,
    "is_active": true
  }
}
```

---

#### budget.threshold_reached `v1`

```json
{
  "event_type": "budget.threshold_reached",
  "payload": {
    "budget_id": "uuid",
    "user_id": "uuid",
    "category_id": "uuid",
    "period_start": "2026-06-01",
    "period_end": "2026-06-30",
    "spent_amount": 40000,
    "limit_amount": 50000,
    "threshold_percent": 80
  }
}
```

Эмитируется **один раз за период** при первом пересечении порога.

---

#### budget.exceeded `v1`

```json
{
  "event_type": "budget.exceeded",
  "payload": {
    "budget_id": "uuid",
    "user_id": "uuid",
    "category_id": "uuid",
    "period_start": "2026-06-01",
    "period_end": "2026-06-30",
    "spent_amount": 52000,
    "limit_amount": 50000
  }
}
```

---

## Consumer Groups

| Service | Group ID | Topics |
|---------|----------|--------|
| user-service | `user-service-v1` | fiscus.auth.events |
| ledger-service | `ledger-service-v1` | fiscus.auth.events |
| budget-service | `budget-service-v1` | fiscus.ledger.events, fiscus.auth.events |
| analytics-service | `analytics-service-v1` | fiscus.auth.events, fiscus.ledger.events, fiscus.budget.events |
| notification-service | `notification-service-v1` | fiscus.auth.events, fiscus.budget.events |

---

## Dead Letter Queue

При 5 неудачных попытках сообщение уходит в `{topic}.dlq`.

Структура DLQ = оригинальный envelope + metadata:

```json
{
  "original_event": { },
  "error": "category not found",
  "failed_at": "2026-06-30T12:00:00Z",
  "retry_count": 5,
  "consumer_group": "budget-service-v1"
}
```

Мониторинг DLQ — alert в production.

---

## Версионирование схем

1. Добавление optional-поля в payload → та же `schema_version`
2. Breaking change → `schema_version: 2`; consumer обрабатывает v1 и v2 параллельно
3. Удаление поля — только после миграции всех consumers

---

## Диаграмма потоков

```mermaid
flowchart LR
    AUTH[auth-service]
    USER[user-service]
    LEDGER[ledger-service]
    BUDGET[budget-service]
    ANALYTICS[analytics-service]
    NOTIFY[notification-service]

    T_AUTH[fiscus.auth.events]
    T_USER[fiscus.user.events]
    T_LEDGER[fiscus.ledger.events]
    T_BUDGET[fiscus.budget.events]

    AUTH --> T_AUTH
    USER --> T_USER
    LEDGER --> T_LEDGER
    BUDGET --> T_BUDGET

    T_AUTH --> USER
    T_AUTH --> LEDGER
    T_AUTH --> ANALYTICS
    T_AUTH --> NOTIFY

    T_LEDGER --> BUDGET
    T_LEDGER --> ANALYTICS

    T_BUDGET --> ANALYTICS
    T_BUDGET --> NOTIFY
```
