# Архитектура Fiscus — Overview

## Цель

Микросервисная система для учёта личных финансов: счета, транзакции, категории, бюджеты, аналитика и уведомления.

Архитектура рассчитана на production-паттерны, но остаётся реалистичной для портфолио: **6 доменных сервисов + gateway**, без избыточного дробления.

## Высокоуровневая схема

```mermaid
flowchart TB
    subgraph clients [Clients]
        WEB[Web App]
        MOB[Mobile - future]
    end

    subgraph edge [Edge]
        GW[api-gateway]
    end

    subgraph core [Core Services]
        AUTH[auth-service]
        USER[user-service]
        LEDGER[ledger-service]
        BUDGET[budget-service]
    end

    subgraph async [Async Consumers]
        ANALYTICS[analytics-service]
        NOTIFY[notification-service]
    end

    subgraph infra [Infrastructure]
        PG[(PostgreSQL)]
        REDIS[(Redis)]
        KAFKA[Kafka]
    end

    WEB --> GW
    MOB --> GW

    GW --> AUTH
    GW --> USER
    GW --> LEDGER
    GW --> BUDGET
    GW --> ANALYTICS

    AUTH --> PG
    USER --> PG
    LEDGER --> PG
    BUDGET --> PG
    ANALYTICS --> PG
    NOTIFY --> PG

    AUTH --> REDIS
    GW --> REDIS

    AUTH -.->|publish| KAFKA
    USER -.->|publish| KAFKA
    LEDGER -.->|publish| KAFKA
    BUDGET -.->|publish| KAFKA

    KAFKA -.->|consume| BUDGET
    KAFKA -.->|consume| ANALYTICS
    KAFKA -.->|consume| NOTIFY
```

## Принципы

| Принцип | Реализация |
|---------|------------|
| Database per service | У каждого сервиса своя PostgreSQL-база |
| Event-driven sync | Kafka для слабой связанности между доменами |
| CQRS (частичный) | `analytics-service` — read model, не источник истины |
| API Gateway | Единая точка входа, JWT-валидация, rate limiting |
| Idempotency | Consumers обрабатывают события идемпотентно по `event_id` |
| Money as integers | Суммы в минорных единицах (`BIGINT`), валюта — `CHAR(3)` ISO 4217 |
| Outbox pattern | Публикация событий через transactional outbox |

## Почему не больше сервисов

| Объединено | Причина |
|------------|---------|
| Accounts + Transactions + Categories → `ledger-service` | Один bounded context «учёт денег»; транзакция всегда привязана к счёту и категории |
| Auth отдельно от User | Разные паттерны нагрузки; credentials изолированы от профиля |
| Analytics отдельно | Read model, масштабируется независимо; тяжёлые агрегации не блокируют запись |

**Не делаем в v1:** multi-tenant B2B, open banking, recurring engine, ML-категоризация — YAGNI.

## Потоки данных

### Регистрация пользователя

```
Client → Gateway → Auth (create credentials)
                 → User  (create profile)   [sync HTTP, saga fallback via events]
Auth  → Kafka: user.registered
User  ← Kafka: user.registered (идемпотентное создание профиля)
Analytics ← Kafka: user.registered (инициализация read model)
```

### Создание транзакции

```
Client → Gateway → Ledger (write DB + outbox)
Ledger → Kafka: transaction.created
Budget      ← recalculate spent for period
Analytics   ← update aggregates
Notification← (optional) large expense alert
```

### Превышение бюджета

```
Budget ← transaction.created / transaction.updated
Budget → Kafka: budget.threshold_reached
Notification ← send alert to user
```

## Синхронная vs асинхронная коммуникация

| Тип | Когда |
|-----|-------|
| Sync HTTP | CRUD в рамках запроса пользователя; Gateway → сервис |
| Async Kafka | Побочные эффекты: аналитика, бюджеты, уведомления |
| Sync HTTP (internal) | Gateway → Auth `/introspect` для валидации JWT |

Между доменными сервисами **нет прямых HTTP-вызовов** (кроме Auth introspect из Gateway). Связь — через события.

## Безопасность

- JWT access token (короткий TTL) + refresh token (rotation, хранение hash в Redis/DB)
- Gateway валидирует подпись JWT; сервисы доверяют `X-User-ID` только от Gateway (mTLS в production)
- Пароли: bcrypt/argon2
- Rate limiting на Gateway (Redis)
- Все суммы и PII — только в TLS

## Масштабирование

| Компонент | Стратегия |
|-----------|-----------|
| Gateway | Horizontal, stateless |
| Auth | Horizontal + Redis для refresh/blacklist |
| Ledger | Horizontal; шардирование по `user_id` в будущем |
| Analytics | Horizontal consumers; партиции Kafka по `user_id` |
| PostgreSQL | Primary + read replicas для Analytics |

## Структура репозитория (целевая)

```
FISCUS/
├── docs/architecture/
├── services/
│   ├── api-gateway/
│   ├── auth-service/
│   ├── user-service/
│   ├── ledger-service/
│   ├── budget-service/
│   ├── analytics-service/
│   └── notification-service/
├── pkg/                    # shared libs (event envelope, errors)
├── web/                    # React frontend
├── docker-compose.yml
└── Makefile
```

## Версионирование API

- Префикс: `/api/v1`
- Breaking changes → `/api/v2`
- События Kafka: поле `schema_version` в envelope

## Следующие шаги

1. `docker-compose.yml` — инфраструктура
2. `auth-service` + `api-gateway`
3. `ledger-service` — ядро продукта
4. `budget-service` + consumers
5. Frontend — dashboard
