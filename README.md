# stream-proxy

Go-сервис между фронтом и [MediaMTX](https://github.com/bluenviron/mediamtx).
Отвечает только за две вещи: валидацию доступа (короткоживущая сессия с TTL)
и проксирование HLS. Права пользователей на объекты и камеры остаются
полностью на стороне внешнего бэкенда (в примерах ниже — Backend, но это может
быть любой сервис) — stream-proxy им не управляет и ничего не знает про базу
данных.

Смысл существования сервиса: не пускать фронт напрямую к MediaMTX и уж тем
более к сырым RTSP-адресам камер. Наружу торчит только сам stream-proxy —
он выдаёт временные, привязанные к конкретному пользователю и объекту
ссылки на HLS-плейлисты.

## Поток данных

```
1. Фронт  → Backend    POST /api/objects/{id}/streams
                   Backend проверяет права, берёт stream_id из БД,
                   подписывает JWT общим секретом
2. Фронт  → Go     POST /stream/session {token}
                   Go валидирует JWT, создаёт сессию (TTL 90s),
                   отдаёт ссылки на плейлисты
3. Фронт  → Go     GET /hls/{session}/{stream}/index.m3u8
                   и сегменты — по тому же префиксу
4. Фронт  → Go     POST /stream/heartbeat?session=...  каждые 30s
5. Фронт  → Go     POST /stream/close?session=...      при выходе
```

Сырой RTSP-адрес нигде не покидает приватную сеть — он нужен только
при регистрации камеры в MediaMTX (см. ниже).

## Структура проекта

```
cmd/server/          точка входа: сборка зависимостей, запуск, graceful shutdown
internal/config/     чтение и валидация переменных окружения
internal/httpapi/     HTTP-хендлеры, роутинг, CORS-мидлварь
internal/proxy/       reverse-proxy к MediaMTX (переписывание CORS/Location)
internal/session/     хранилище сессий (интерфейс Store + in-memory реализация)
mediamtx.yml          конфиг авторизации MediaMTX (внутренняя docker-сеть)
get_token.sh          локальная генерация тестового JWT (эмулирует бэкенд)

docker-compose.yml           база: общие сервисы, сети, зависимости
docker-compose.override.yml  подхватывается автоматически локально (порты, dev CORS)
docker-compose.prod.yml      запускается явно через -f (хардненинг, allowlist CORS)
```

## API

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/stream/session` | обменять JWT на сессию и ссылки на плейлисты |
| `POST` | `/stream/heartbeat?session=` | продлить сессию (вызывать каждые 30s) |
| `POST` | `/stream/close?session=` | явно закрыть сессию |
| `GET`  | `/hls/{session}/{stream}/{resource}` | плейлист/сегмент HLS |
| `GET`  | `/healthz` | liveness-проверка |

## Переменные окружения

Полный список и примеры значений — в [`.env.example`](.env.example).
Для локального запуска: `cp .env.example .env` и подставить свои значения.

| Переменная | Обязательна | Назначение |
|---|---|---|
| `STREAM_JWT_SECRET` | да | общий секрет с бэкендом для проверки подписи токена |
| `MEDIAMTX_URL` | да | адрес MediaMTX внутри сети, напр. `http://mediamtx:8888` |
| `PUBLIC_BASE_URL` | да | публичный адрес этого сервиса, для сборки ссылок в ответе |
| `APP_ENV` | нет, по умолчанию `development` | `development` или `production` |
| `ALLOWED_ORIGINS` | да, если `APP_ENV=production` | список разрешённых Origin через запятую; сервис не стартует без него в проде |
| `MEDIAMTX_API_PASS` | нужна docker-compose | пароль `apiuser` в `mediamtx.yml` (control API) |
| `LISTEN_ADDR` | нет, по умолчанию `:8080` | адрес, на котором слушает HTTP-сервер |
| `MEDIAMTX_API_BIND_ADDR` | нет, только `docker-compose.prod.yml` | адрес хоста для публикации порта control API MediaMTX (по умолчанию `127.0.0.1`) |
| `STREAM_PROXY_BIND_ADDR` | нет, только `docker-compose.prod.yml` | адрес хоста для публикации порта stream-proxy (по умолчанию `127.0.0.1`) |

## Как поднять проект

### Локально (без Docker)

Нужен Go 1.22+.

```bash
cp .env.example .env    # и подставить свои значения
go run ./cmd/server
```

Проверить, что сервис жив:

```bash
curl http://localhost:8080/healthz
```

Сгенерировать тестовый JWT и вручную дёрнуть `/stream/session`
(секрет берётся из `.env`):

```bash
./get_token.sh test1
```

### Через docker-compose — локальная разработка

```bash
cp .env.example .env    # и подставить свои значения; APP_ENV=development
docker compose up -d --build
```

`docker-compose.override.yml` подхватывается автоматически: публикует
`stream-proxy:8080` и `mediamtx:9997/8554` на `localhost` для удобной
локальной отладки, CORS разрешает любой Origin.

### Через docker-compose — прод

```bash
cp .env.example .env
# APP_ENV=production, ALLOWED_ORIGINS=https://ваш-фронт.example.com, ...
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
```

`docker-compose.override.yml` при этом НЕ подхватывается (он только для
`docker compose up` без флагов `-f`). Прод-профиль включает: строгий
CORS-allowlist, read-only root filesystem, `cap_drop: [ALL]`,
`no-new-privileges`, лимиты CPU/памяти, ротацию логов, healthcheck для
stream-proxy и публикацию портов только на `127.0.0.1` по умолчанию
(см. `MEDIAMTX_API_BIND_ADDR`/`STREAM_PROXY_BIND_ADDR` выше). RTSP-порт
MediaMTX (8554) в проде не публикуется вовсе — он нужен только для
локальной отладки, в рабочем флоу камеры подключаются через `source`
(pull), а не публикуют поток в MediaMTX.

TLS сервис не терминирует — предполагается внешний reverse-proxy/
балансировщик перед `stream-proxy`.

### Полезные команды (Makefile)

```bash
make build          # собрать бинарник в bin/stream-proxy
make run             # собрать и запустить локально
make fmt             # gofmt
make vet             # go vet
make lint            # golangci-lint (нужен установленный golangci-lint)
make tidy            # go mod tidy
make docker-up       # docker compose up (локально, с override)
make docker-up-prod  # docker compose up (прод-профиль)
make docker-down-prod
```

## Регистрация камеры (разовая операция из Backend)

При создании записи в таблице `streams (id, object_id, link)` —
добавляем путь в MediaMTX, где имя пути = `id` из вашей таблицы:

```Backend
$http->post("http://mediamtx:9997/v3/config/paths/add/{$streamId}", [
    'json' => [
        'source'                   => $rtspLink,   // rtsp://user:pass@camera/...
        'sourceOnDemand'           => true,        // подключаться только когда смотрят
        'sourceOnDemandCloseAfter' => '30s',
    ],
]);
```

`sourceOnDemand: true` важен: MediaMTX не будет держать соединение
со всеми камерами круглосуточно, а поднимет его при первом зрителе.

## Выдача токена из Backend (firebase/Backend-jwt)

```Backend
use Firebase\JWT\JWT;

$streamIds = Stream::where('object_id', $objectId)->pluck('id')->all();

$token = JWT::encode([
    'user_id'    => (string) $user->id,
    'object_id'  => (string) $objectId,
    'stream_ids' => array_map('strval', $streamIds),
    'exp'        => time() + 60,   // токен одноразовый и короткий
    'iat'        => time(),
], env('STREAM_JWT_SECRET'), 'HS256');

return response()->json(['token' => $token]);
```

`stream_ids` обязательно строками — Go ожидает `[]string`.

## Фронтенд (hls.js)

```js
const { token } = await (await fetch('/api/objects/42/streams')).json();

const res = await fetch('https://stream.example.com/stream/session', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ token }),
});
const { session_id, streams, heartbeat_interval } = await res.json();

const hls = new Hls();
hls.loadSource(streams[0].url);
hls.attachMedia(document.querySelector('video'));

// Heartbeat только пока вкладка активна и видео играет
const beat = setInterval(() => {
  if (document.hidden) return;
  fetch(`https://stream.example.com/stream/heartbeat?session=${session_id}`,
        { method: 'POST' });
}, heartbeat_interval * 1000);

window.addEventListener('pagehide', () => {
  clearInterval(beat);
  navigator.sendBeacon(
    `https://stream.example.com/stream/close?session=${session_id}`);
});
```

## Безопасность и границы ответственности

- `mediamtx.yml` даёт внутреннему пользователю `any` доступ без пароля:
  MediaMTX слушает только во внутренней docker-сети (`internal: true`,
  портов наружу нет), доступ к камерам для внешнего мира целиком идёт
  через сессионный слой stream-proxy.
- Проверка прав пользователя на объект/камеру — зона ответственности
  внешнего бэкенда (Backend или любого другого). stream-proxy доверяет
  содержимому уже подписанного JWT и больше ничего не проверяет.
- JWT валидируется с явным пином алгоритма (`HS256`), чтобы исключить
  атаку через подмену на `none` или через alg confusion.
- CORS управляется `APP_ENV`/`ALLOWED_ORIGINS` (см. таблицу переменных
  выше): в проде сервис не запустится с открытым для любого Origin CORS.
- ⚠️ `mediamtx.yml` использует `pass: ${MEDIAMTX_API_PASS}` в расчёте на
  подстановку переменной окружения внутри yml-файла — это не официально
  задокументированный механизм MediaMTX. После деплоя проверьте, что
  `apiuser` реально требует пароль (запрос к control API без
  `Authorization` должен вернуть 401); если нет — перенесите
  `authInternalUsers` в переменную окружения `MTX_AUTHINTERNALUSERS`
  (JSON-массив, официальный override-механизм MediaMTX).
- В `docker-compose.prod.yml` control API MediaMTX и порт stream-proxy
  публикуются только на `127.0.0.1` по умолчанию — доступ снаружи хоста
  требует осознанной смены `MEDIAMTX_API_BIND_ADDR`/`STREAM_PROXY_BIND_ADDR`
  и своего firewall-правила.

## Масштабирование

`internal/session.Store` — интерфейс с единственной реализацией,
`MemoryStore`. Она работает только при одном инстансе Go: heartbeat может
прилететь на другой под, который про сессию не знает. При нескольких
инстансах — либо sticky sessions на балансировщике, либо Redis-бэкенд
поверх того же интерфейса (набор команд и обоснование описаны в doc-
комментарии к `Store` в [`internal/session/store.go`](internal/session/store.go)).

## Тесты

Автотестов пока нет — вынесено за рамки текущей итерации.

## Лицензия

[MIT](LICENSE)
