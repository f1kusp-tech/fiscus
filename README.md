# Fiscus

SaaS-платформа для управления личными финансами: счета, операции, переводы, бюджеты, цели накопления и аналитика.

Микросервисная архитектура на Go, React-интерфейс, Kafka для асинхронных событий.

**Платформы:** Linux, macOS, Windows (Docker Desktop + WSL2 рекомендуется на Windows).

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

| Инструмент | Версия | Зачем |
|------------|--------|-------|
| [Docker Desktop](https://www.docker.com/products/docker-desktop/) | актуальная | Запуск всего стека |
| [Node.js](https://nodejs.org/) | 20+ | Скрипты `npm run`, frontend |
| [Go](https://go.dev/) | 1.23+ | Локальная разработка backend (опционально) |

На **Windows** рекомендуется [WSL2](https://learn.microsoft.com/windows/wsl/) + Docker Desktop с бэкендом WSL — так же, как на Linux.

## Быстрый старт

Клонируйте репозиторий и поднимите стек одной из команд (эквивалентны):

```bash
git clone https://github.com/<your-org>/fiscus.git
cd fiscus
npm run init
npm run up
```

или с Make (Linux/macOS/Git Bash):

```bash
make init
make up
```

Первый запуск собирает образы и поднимает весь стек (может занять несколько минут).

| Сервис | URL |
|--------|-----|
| **Web UI** | http://localhost:3000 |
| API Gateway | http://localhost:8080 |

Создайте аккаунт на http://localhost:3000/register  
Пароль: минимум 8 символов, буквы и цифры (например `Test1234!`).

### Windows (PowerShell)

```powershell
git clone https://github.com/<your-org>/fiscus.git
cd fiscus
npm run init
npm run up
```

Если `npm` недоступен, скопируйте env вручную: `Copy-Item .env.example .env`, затем `docker compose up -d --build`.

### macOS

Те же команды `npm run init && npm run up`. Убедитесь, что Docker Desktop запущен.

## Разработка

### Backend

```bash
go build ./...
go test ./...
# или
npm run build:go
npm test
```

Интеграционный тест seed категорий (стек должен быть запущен):

```bash
# Linux / macOS / Git Bash
DATABASE_URL='postgres://fiscus:fiscus@localhost:5432/fiscus_ledger?sslmode=disable' \
  go test ./services/ledger-service/internal/repository/ -run TestSeedDefaultCategories -v
```

```powershell
# Windows PowerShell
$env:DATABASE_URL='postgres://fiscus:fiscus@localhost:5432/fiscus_ledger?sslmode=disable'
go test ./services/ledger-service/internal/repository/ -run TestSeedDefaultCategories -v
```

### Frontend

```bash
npm run web:dev
```

Vite проксирует `/api` → `http://127.0.0.1:8080` (API gateway из Docker).

### Полезные команды

| npm | make | Действие |
|-----|------|----------|
| `npm run up` | `make up` | Поднять стек |
| `npm run down` | `make down` | Остановить |
| `npm run down:volumes` | `make down-volumes` | Остановить и удалить данные БД |
| `npm run build` | `make build` | Пересобрать образы |
| `npm run logs` | `make logs` | Логи |
| `npm run web:dev` | `make web-dev` | Frontend dev-сервер |
| `npm run tidy` | `make tidy` | `go mod tidy` |

Скрипты в `scripts/` используют Node.js и работают одинаково на всех ОС (в т.ч. вызывают `docker compose` или `docker-compose`).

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

Скопируйте `.env.example` в `.env` (`npm run init` или `make init`). Docker Compose подставляет:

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
npm run down:volumes
# или: docker compose down -v
```

## Структура репозитория

```
fiscus/
├── services/          # микросервисы (Go)
├── pkg/               # общие пакеты
├── web/               # React frontend
├── scripts/           # кроссплатформенные dev-скрипты (Node)
├── deploy/            # init-скрипты (PostgreSQL)
├── docs/architecture/ # схемы и описание
├── docker-compose.yml
├── package.json       # npm run up/down/...
└── Makefile           # обёртка над теми же командами
```

## Лицензия

[MIT](LICENSE)
