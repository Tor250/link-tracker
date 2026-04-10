# LinkTracker

**LinkTracker** – Telegram-бот, который отслеживает изменения на веб-страницах и оперативно информирует пользователя о них.

## Быстрый старт

### 1. Установка зависимостей

```bash
go mod tidy
```

### 2. Настройка конфигурации

Создай файл `.env` в корне проекта:

```bash
APP_TELEGRAM_TOKEN=your_telegram_bot_token
LOG_LEVEL=info
SCRAPPER_URL=http://localhost:8080
BOT_URL=http://localhost:8081
```


### 3. Загрузка переменных окружения
```bash
export $(cat .env | xargs)
```


### 4. Сборка проекта

```bash
make build
```

### 5. Запуск сервисов

```bash
./bin/bot &
./bin/scrapper &
```

## Тестирование

### Unit тесты

```bash
make test
```

### Интеграционные тесты

Интеграционные тесты используют Testcontainers для запуска реальных сервисов в Docker контейнерах.

```bash
# Сборка Docker образа для Scrapper
make test-integration
```

Интеграционные тесты проверяют:
- Запуск Scrapper сервиса в контейнере
- Регистрацию чатов через HTTP API
- Добавление/удаление ссылок для отслеживания
- Получение списка отслеживаемых ссылок