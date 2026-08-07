# stream-proxy

Go-сервис между фронтом и [MediaMTX](https://github.com/bluenviron/mediamtx).
Обменивает короткоживущий JWT (выдаёт внешний бэкенд) на сессионные
HLS-ссылки и проксирует плейлисты/сегменты. Камеры, их RTSP-адреса и
control API MediaMTX наружу не торчат — виден только сам stream-proxy.

## Поток данных

```
1. Фронт → Backend  POST /api/objects/{id}/streams
                     проверка прав, подпись JWT общим секретом
2. Фронт → Go       POST /stream/session {token}
                     валидация JWT, сессия (TTL 90s), ссылки на плейлисты
3. Фронт → Go       GET /hls/{session}/{stream}/index.m3u8 и сегменты
4. Фронт → Go       POST /stream/heartbeat?session=...  каждые 30s
5. Фронт → Go       POST /stream/close?session=...      при выходе
```

Сырой RTSP-адрес нигде не покидает приватную сеть.

## Структура проекта

```
cmd/server/          точка входа: сборка зависимостей, запуск, graceful shutdown
internal/config/     чтение и валидация переменных окружения
internal/httpapi/    HTTP-хендлеры, роутинг, CORS-мидлварь
internal/proxy/      reverse-proxy к MediaMTX (переписывание CORS/Location)
internal/session/    хранилище сессий (интерфейс Store + in-memory реализация)
mediamtx.yml         конфиг авторизации MediaMTX
get_token.sh         локальная генерация тестового JWT

docker-compose.yml           база: сервисы, сети, зависимости
docker-compose.override.yml  локально, подхватывается автоматически
docker-compose.prod.yml      прод, запускается явно через -f
```

## API

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/stream/session` | обменять JWT на сессию и ссылки на плейлисты |
| `POST` | `/stream/heartbeat?session=` | продлить сессию (каждые 30s) |
| `POST` | `/stream/close?session=` | закрыть сессию |
| `GET`  | `/hls/{session}/{stream}/{resource}` | плейлист/сегмент HLS |
| `GET`  | `/healthz` | liveness-проверка |

## Переменные окружения

Полный список — в [`.env.example`](.env.example): `cp .env.example .env`.

| Переменная | Обязательна | Назначение |
|---|---|---|
| `STREAM_JWT_SECRET` | да | секрет для проверки подписи JWT |
| `MEDIAMTX_URL` | да | адрес MediaMTX внутри сети |
| `PUBLIC_BASE_URL` | да | публичный адрес сервиса, для ссылок в ответе |
| `APP_ENV` | нет (`development`) | `development` \| `production` |
| `ALLOWED_ORIGINS` | да при `APP_ENV=production` | allowlist Origin через запятую |
| `MEDIAMTX_API_PASS` | для docker-compose | пароль `apiuser` в `mediamtx.yml` |
| `LISTEN_ADDR` | нет (`:8080`) | адрес HTTP-сервера |
| `MEDIAMTX_API_BIND_ADDR` | нет (`127.0.0.1`) | только `docker-compose.prod.yml` |
| `STREAM_PROXY_BIND_ADDR` | нет (`127.0.0.1`) | только `docker-compose.prod.yml` |

## Запуск

**Локально:**

```bash
cp .env.example .env
go run ./cmd/server
```

**Docker, локальная разработка** (порты на `localhost`, CORS открыт для любого Origin):

```bash
cp .env.example .env
docker compose up -d --build
```

**Docker, прод** (строгий CORS-allowlist, read-only rootfs, `cap_drop: [ALL]`,
лимиты ресурсов, healthcheck, порты только на `127.0.0.1`; TLS не
терминирует — нужен внешний reverse-proxy):

```bash
cp .env.example .env   # APP_ENV=production, ALLOWED_ORIGINS=...
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
```

**Makefile:** `build`, `run`, `fmt`, `vet`, `lint`, `tidy`, `docker-up`,
`docker-up-prod`, `docker-down-prod`.

## Безопасность

- JWT: алгоритм пинится (`HS256`) — защита от alg confusion и `none`.
- CORS: `APP_ENV=production` требует `ALLOWED_ORIGINS`, иначе сервис не стартует.
- `mediamtx.yml`: пользователь `any` без пароля безопасен только потому,
  что MediaMTX слушает исключительно во внутренней docker-сети без портов наружу.

## Лицензия

[MIT](LICENSE)
