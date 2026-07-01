# Сервисы и границы

## Сводная таблица

| Сервис | База | Redis | Kafka | Ответственность |
|--------|------|-------|-------|-----------------|
| api-gateway | — | ✓ | — | Routing, JWT, rate limit, CORS |
| auth-service | auth_db | ✓ | produce | Credentials, tokens, sessions |
| user-service | user_db | — | produce/consume | Profile, preferences |
| ledger-service | ledger_db | — | produce | Accounts, categories, transactions |
| budget-service | budget_db | — | produce/consume | Budgets, period tracking |
| analytics-service | analytics_db | ✓ | consume | Dashboards, trends, reports |
| notification-service | notify_db | — | consume | Email, in-app notifications |

---

## api-gateway

**Порт:** `8080`

Единая точка входа. Не содержит бизнес-логики.

### Обязанности

- Маршрутизация к downstream-сервисам
- Валидация JWT (публичный ключ Auth)
- Проброс заголовков: `X-User-ID`, `X-Request-ID`, `X-Correlation-ID`
- Rate limiting (Redis, sliding window per IP / per user)
- CORS, request size limits
- Health aggregation (`/health`)

### Маршруты

| Method | Path | Upstream |
|--------|------|----------|
| POST | `/api/v1/auth/register` | auth-service |
| POST | `/api/v1/auth/login` | auth-service |
| POST | `/api/v1/auth/refresh` | auth-service |
| POST | `/api/v1/auth/logout` | auth-service |
| GET/PATCH | `/api/v1/me` | user-service |
| CRUD | `/api/v1/accounts/*` | ledger-service |
| CRUD | `/api/v1/categories/*` | ledger-service |
| CRUD | `/api/v1/transactions/*` | ledger-service |
| CRUD | `/api/v1/budgets/*` | budget-service |
| GET | `/api/v1/analytics/*` | analytics-service |
| GET | `/api/v1/notifications/*` | notification-service |

### Публичные маршруты (без JWT)

- `POST /api/v1/auth/register`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/refresh`
- `GET /health`

---

## auth-service

**Порт:** `8081` | **БД:** `auth_db`

### Bounded context

Идентификация и аутентификация. Не хранит профиль, настройки, финансовые данные.

### Сущности

- `User` (id, email, password_hash)
- `RefreshToken` (hash, expiry, revocation)

### API (internal + public via gateway)

```
POST   /register          { email, password }
POST   /login             { email, password } → { access_token, refresh_token }
POST   /refresh           { refresh_token }   → { access_token, refresh_token }
POST   /logout            { refresh_token }
GET    /introspect        Authorization: Bearer → { user_id, exp }  [gateway only]
GET    /health
```

### События (produce)

| Event | Trigger |
|-------|---------|
| `user.registered` | Успешная регистрация |
| `user.deleted` | Удаление аккаунта |

### Redis

- Blacklist revoked access tokens (до expiry)
- Rate limit login attempts per email

---

## user-service

**Порт:** `8082` | **БД:** `user_db`

### Bounded context

Профиль и пользовательские настройки. Не знает о паролях и транзакциях.

### Сущности

- `Profile` (display_name, avatar, timezone, default_currency, locale)
- `UserSettings` (notifications enabled, theme, etc.)

### API

```
GET    /me
PATCH  /me                { display_name?, timezone?, default_currency?, locale? }
DELETE /me                  → cascade via events
GET    /health
```

### События

| Direction | Event |
|-----------|-------|
| consume | `user.registered` → создать профиль с defaults |
| consume | `user.deleted` → soft-delete профиля |
| produce | `user.profile_updated` |

### Defaults при регистрации

- `timezone`: UTC
- `default_currency`: USD
- `locale`: en

---

## ledger-service

**Порт:** `8083` | **БД:** `ledger_db`

### Bounded context

Ядро продукта: счета, категории, транзакции, переводы между своими счетами.

### Сущности

- `Account` — checking, savings, credit, cash, investment
- `Category` — иерархия, type: income | expense
- `Transaction` — expense, income, transfer
- `TransferPair` — связь двух ног перевода

### Инварианты

- `amount` всегда положительный; знак определяется `type`
- Баланс счёта = `initial_balance` + SUM(transactions)
- Transfer создаёт две транзакции с общим `transfer_pair_id`
- Удаление счёта с транзакциями → soft archive, не hard delete
- Категория `type=expense` не может быть назначена на `type=income` транзакцию

### API

```
GET/POST        /accounts
GET/PATCH/DELETE /accounts/:id

GET/POST        /categories
GET/PATCH/DELETE /categories/:id

GET/POST        /transactions
GET/PATCH/DELETE /transactions/:id
POST            /transfers          { from_account_id, to_account_id, amount, date, description? }
```

### События (produce)

| Event | Trigger |
|-------|---------|
| `account.created` | Новый счёт |
| `account.updated` | Изменение названия/архивация |
| `account.deleted` | Архивация |
| `category.created` | Новая категория |
| `category.updated` | Изменение |
| `category.deleted` | Удаление (если нет транзакций) |
| `transaction.created` | Новая транзакция |
| `transaction.updated` | Изменение |
| `transaction.deleted` | Удаление |
| `transfer.completed` | Успешный перевод |

### Системные категории

При `user.registered` ledger-service создаёт дефолтный набор (Food, Transport, Salary, etc.) — consume события, идемпотентно.

---

## budget-service

**Порт:** `8084` | **БД:** `budget_db`

### Bounded context

Бюджеты по категориям за период. Не хранит транзакции — только агрегированный `spent_amount`.

### Сущности

- `Budget` — лимит, период, категория, порог алерта
- `BudgetPeriod` — конкретный расчётный период со `spent_amount`

### API

```
GET/POST        /budgets
GET/PATCH/DELETE /budgets/:id
GET             /budgets/:id/periods
GET             /budgets/:id/current    → текущий период + spent + remaining
```

### События

| Direction | Event | Действие |
|-----------|-------|----------|
| consume | `transaction.created` | +spent если expense и категория совпадает |
| consume | `transaction.updated` | Пересчёт delta |
| consume | `transaction.deleted` | -spent |
| consume | `category.deleted` | Деактивировать связанные бюджеты |
| produce | `budget.created` | |
| produce | `budget.updated` | |
| produce | `budget.threshold_reached` | spent >= threshold% |
| produce | `budget.exceeded` | spent >= 100% |

---

## analytics-service

**Порт:** `8085` | **БД:** `analytics_db` | **Redis:** кэш дашборда

### Bounded context

Read-only агрегаты для UI. **Не источник истины.** Данные восстанавливаются из Kafka.

### Read models

- `MonthlySummary` — income/expense по месяцам
- `CategorySpending` — расходы по категориям за период
- `AccountBalanceHistory` — снимки баланса (daily)
- `CashflowTrend` — rolling 30/90 days

### API

```
GET /analytics/dashboard          → summary cards (month income, expense, net)
GET /analytics/cashflow           ?from=&to=&granularity=day|week|month
GET /analytics/categories           ?from=&to=  → pie/bar data
GET /analytics/accounts/:id/history ?from=&to=
```

### События (consume only)

Все события из `ledger.events` + `user.registered` для инициализации.

### Кэш

Redis TTL 60s для `/dashboard` — снижает нагрузку при частых обновлениях UI.

---

## notification-service

**Порт:** `8086` | **БД:** `notify_db`

### Bounded context

Доставка уведомлений. Не принимает бизнес-решений — только реагирует на события.

### Сущности

- `Notification` — in-app запись
- `NotificationPreference` — каналы (email, in_app)
- `DeliveryLog` — audit отправок

### API

```
GET    /notifications              ?page=&limit=
PATCH  /notifications/:id/read
GET    /preferences
PATCH  /preferences
```

### События (consume)

| Event | Действие |
|-------|----------|
| `budget.threshold_reached` | In-app + email (если enabled) |
| `budget.exceeded` | In-app + email |
| `user.registered` | Welcome notification |

### Каналы v1

- In-app (обязательно)
- Email (SMTP, опционально через ENV)

---

## Межсервисные контракты

### Заголовки (Gateway → Service)

```
X-User-ID:        <uuid>
X-Request-ID:     <uuid>
X-Correlation-ID: <uuid>
Authorization:    Bearer <jwt>   # только если сервису нужен raw token
```

### Формат ошибок (единый)

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "amount must be positive",
    "details": [{ "field": "amount", "reason": "min" }]
  },
  "request_id": "uuid"
}
```

### Коды ошибок

| HTTP | Code | Когда |
|------|------|-------|
| 400 | VALIDATION_ERROR | Невалидный input |
| 401 | UNAUTHORIZED | Нет/просрочен token |
| 403 | FORBIDDEN | Чужой ресурс |
| 404 | NOT_FOUND | Ресурс не найден |
| 409 | CONFLICT | Дубликат email, активные транзакции |
| 422 | BUSINESS_RULE | Нарушение инварианта (баланс, тип категории) |
| 429 | RATE_LIMITED | Gateway |
| 500 | INTERNAL | Неожиданная ошибка |

---

## Saga: регистрация

```
1. Gateway → Auth.register(email, password)
2. Auth: INSERT user, OUTBOX user.registered, return tokens
3. Kafka → User: create profile (idempotent)
4. Kafka → Ledger: create default categories (idempotent)
5. Kafka → Analytics: init user partition (idempotent)
6. Kafka → Notification: welcome (idempotent)
```

Компенсация при сбое User-consumer не нужна — eventual consistency; профиль создастся при ретрае. Auth — source of truth для user_id.
