# Fiscus

SaaS-платформа для управления личными финансами: счета, операции, переводы, бюджеты, цели накопления и аналитика.

Микросервисная архитектура на Go, React-интерфейс, Kafka для асинхронных событий.

## Возможности

- Регистрация и авторизация (JWT + refresh tokens)
- Счета и транзакции (доходы, расходы, переводы)
- Категории с автоматическим seed при регистрации
- Бюджеты по категориям с оповещениями о превышении
- Цели накопления с отслеживанием прогресса
- Дашборд: cashflow, расходы по категориям, сводка за месяц
- Уведомления (in-app)

## Стек

| Слой | Технологии |
|------|------------|
| Frontend | React 19, Vite, React Router |
| API | Go, chi, API Gateway |
| Данные | PostgreSQL 16, Redis |
| События | Apache Kafka |
| Инфра | Docker Compose |

## Требования

- Docker и Docker Compose
- Для локальной разработки: Go 1.23+, Node.js 22+

## Быстрый старт

```bash
git clone https://github.com/<your-org>/fiscus.git
cd fiscus
cp .env.example .env
make up
```

Первый запуск собирает образы и поднимает весь стек (может занять несколько минут).

| Сервис | URL |
|--------|-----|
| **Web UI** | http://localhost:3000 |
| API Gateway | http://localhost:8080 |

Создайте аккаунт на http://localhost:3000/register  
Пароль: минимум 8 символов, буквы и цифры (например `Test1234!`).

## Разработка

### Backend

```bash
go build ./...
go test ./...
```

Интеграционный тест seed категорий (опционально):

```bash
DATABASE_URL='postgres://fiscus:fiscus@localhost:5432/fiscus_ledger?sslmode=disable' \
  go test ./services/ledger-service/internal/repository/ -run TestSeedDefaultCategories -v
```

### Frontend

```bash
make web-dev
```

Vite проксирует `/api` → `http://localhost:8080`.

### Полезные команды

```bash
make up      # поднять стек
make down    # остановить
make build   # пересобрать образы
make logs    # логи всех сервисов
make tidy    # go mod tidy
```

## Архитектура

```
web → api-gateway → auth | user | ledger | budget | analytics | notification
                         ↓
                       Kafka → async consumers
```

Документация: [`docs/architecture/`](docs/architecture/)

### Сервисы

| Сервис | Порт | Назначение |
|--------|------|------------|
| api-gateway | 8080 | Маршрутизация, JWT introspection |
| auth-service | 8081 | Регистрация, логин, токены |
| user-service | 8082 | Профиль пользователя |
| ledger-service | 8083 | Счета, категории, транзакции |
| budget-service | 8084 | Бюджеты и цели |
| analytics-service | 8085 | Агрегаты и отчёты |
| notification-service | 8086 | Уведомления |
| web | 3000 | React UI |

## Переменные окружения

Скопируйте `.env.example` в `.env` (`make init`). Docker Compose подставляет:

| Переменная | Описание |
|------------|----------|
| `JWT_SECRET` | Секрет подписи JWT (обязательно сменить в production) |
| `INTERNAL_SERVICE_SECRET` | Секрет межсервисных вызовов |
| `JWT_ACCESS_TTL` / `JWT_REFRESH_TTL` | Время жизни токенов |
| `RATE_LIMIT_RPM` | Лимит запросов на gateway |

> **Важно:** пароли `fiscus:fiscus` в `docker-compose.yml` — только для локальной разработки.

## Личные данные и GitHub

В репозитории **нет**:
- дампов PostgreSQL / Redis;
- seed-скриптов с пользователями;
- файла `.env` (в `.gitignore`).

Миграции создают только пустые таблицы. Тестовые аккаунты появляются при локальной регистрации и хранятся в Docker-томе `postgres_data` на вашей машине — **он не попадает в git**.

Перед публикацией убедитесь:

```bash
git status          # .env не должен быть в списке
git check-ignore -v .env
```

Чтобы удалить локальные данные БД:

```bash
docker compose down -v
```

## Структура репозитория

```
fiscus/
├── services/          # микросервисы (Go)
├── pkg/               # общие пакеты
├── web/               # React frontend
├── deploy/            # init-скрипты (PostgreSQL)
├── docs/architecture/ # схемы и описание
├── docker-compose.yml
└── Makefile
```

## Лицензия

[MIT](LICENSE)
