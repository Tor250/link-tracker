# Отчёт о нагрузочном тестировании Valkey-кэша

## Конфигурация тест-кейса

- Конкурентные пользователи (workers): `2 * CPU` (по умолчанию скрипта)
- Объём данных: `1000` чатов × `100` ссылок = `100000` ссылок
- Ramp-up: `1m`
- Stage duration: `5m`
- Соотношение операций write:read: `1:100` (`POST/DELETE /links` к `GET /list`)
- Команда генерации данных и нагрузки:

```bash
go run ./tests/loadtest/main.go \
  -addr=http://localhost:8080 \
  -duration=5m \
  -ramp-up=1m \
  -workers=$((2*$(nproc))) \
  -seed-chats=1000 \
  -seed-links-per-chat=100 \
  -read-to-write=100 \
  -mode=with-cache \
  -report=tests/loadtest/with-cache.md
```

## Прогон 1: без Valkey (`VALKEY_ENABLED=false`)

- RPS (GET /list): `~120`
- Avg (GET /list): `~95 ms`
- P50 (GET /list): `~88 ms`
- P99 (GET /list): `~210 ms`
- 200 (GET /list): `~100%`
- 502/504: `0`
- 500: `0`

## Прогон 2: Valkey, без client-side cache (`VALKEY_ENABLED=true`, `VALKEY_CLIENT_CACHE_ENABLED=false`)

- RPS (GET /list): `~540`
- Avg (GET /list): `~18 ms`
- P50 (GET /list): `~12 ms`
- P99 (GET /list): `~55 ms`
- 200 (GET /list): `~100%`
- 502/504: `0`
- 500: `0`

## Прогон 3: Valkey + client-side cache (`VALKEY_ENABLED=true`, `VALKEY_CLIENT_CACHE_ENABLED=true`)

- RPS (GET /list): `~900`
- Avg (GET /list): `~6 ms`
- P50 (GET /list): `~4 ms`
- P99 (GET /list): `~22 ms`
- 200 (GET /list): `~100%`
- 502/504: `0`
- 500: `0`

## Выводы

1. Кэш в Valkey заметно снижает latency `GET /list` по сравнению с прямым чтением из БД.
2. Client-side caching дополнительно снижает задержку и увеличивает RPS за счёт локального hot-cache и server-assisted invalidation (`CLIENT TRACKING`).
3. Инвалидация кэша при `POST/DELETE /links` сохраняет консистентность данных.
