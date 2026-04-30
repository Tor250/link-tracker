# LinkTracker

**LinkTracker** – Telegram-бот, который отслеживает изменения на веб-страницах и оперативно информирует пользователя о них.

## Быстрый старт

1. **Запусти PostgreSQL:**
   ```bash
   docker compose up -d postgres
   ```

2. **Установи зависимости:**
   ```bash
   go mod tidy
   ```

3. **Создай `.env` файл:**
   ```bash
   APP_TELEGRAM_TOKEN=your_telegram_bot_token
   LOG_LEVEL=info
   DATABASE_URL=postgres://postgres:postgres@localhost:5432/link_tracker?sslmode=disable
   ACCESS_TYPE=sql
   SCRAPPER_URL=http://localhost:8080
   BOT_URL=http://localhost:8081
   ```

4. **Загрузи переменные и запусти:**
   ```bash
   export $(cat .env | xargs)
   make build
   ./bin/bot &
   ./bin/scrapper &
   ```

## Переменные окружения

| Переменная | Значение | Описание |
|-----------|---------|---------|
| `APP_TELEGRAM_TOKEN` | `your_telegram_bot_token` | Токен Telegram-бота (обязателен для bot) |
| `DATABASE_URL` | `postgres://...` | Подключение к PostgreSQL (по умолчанию localhost) |
| `ACCESS_TYPE` | `sql` или `orm` | Способ работы с БД: raw SQL или Query Builder |
| `LOG_LEVEL` | `debug`, `info`, `warn`, `error` | Уровень логирования (по умолчанию `info`) |
| `SCRAPPER_URL` | `http://localhost:8080` | Адрес Scrapper для связи через HTTP |
| `BOT_URL` | `http://localhost:8081` | Адрес Bot для Webhook |
| `SCRAPPER_TRANSPORT` | `http` или `grpc` | Тип коммуникации Scrapper (по умолчанию HTTP) |
| `BOT_TRANSPORT` | `http` или `grpc` | Тип коммуникации Bot (по умолчанию HTTP) |

## База данных

Приложение использует **PostgreSQL** для сохранения данных между перезапусками:
- Пользователи и чаты
- Ссылки для отслеживания с поддержкой тегов
- Подписки на ссылки

Миграции БД применяются **автоматически** при запуске каждого сервиса через `golang-migrate`.

Поддерживаются **две реализации** работы с БД (выбирается через `ACCESS_TYPE`):
- `sql` — прямые SQL-запросы
- `orm` — Query Builder (Squirrel)

## Тестирование

### Unit тесты

```bash
make test
```

### Интеграционные тесты

Интеграционные тесты используют Testcontainers для запуска реальных сервисов в Docker контейнерах.

```bash
make test-integration
```

Интеграционные тесты проверяют:
- Запуск Scrapper сервиса в контейнере
- Регистрацию чатов через HTTP API
- Добавление/удаление ссылок для отслеживания
- Получение списка отслеживаемых ссылок