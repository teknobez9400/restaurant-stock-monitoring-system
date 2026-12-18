# Restaurant Stock Monitoring

Система учёта движения продуктов, контроля остатков и сроков годности,
формирования стоп-листа блюд и рекомендаций по приоритетной продаже.

**Стек:** Go (net/http, gorilla/websocket, pgx/v5, JWT, Prometheus) +
PostgreSQL 16 + React 18 (CDN-free, через локальные вендорные файлы) +
Babel Standalone (компиляция JSX в браузере).

## Возможности

### Базовый функционал поставок
- Получение новой поставки (`POST /api/supply`, роль `storekeeper`)
- Регистрация партий продуктов (каждая позиция — отдельная партия)
- Учёт количества продукции
- Расчёт срока годности каждой партии (`now + shelf_life_hours`)
- Просмотр текущих складских остатков (`GET /api/stock`)

### Базовый функционал заказов
- Получение нового заказа (`POST /api/order`, роль `waiter`)
- Проверка доступности ингредиентов (по неистёкшим партиям, в транзакции)
- Списание продуктов со склада по FEFO
- Отказ при нехватке (`status="rejected"`, причина сохраняется)
- Автоматическое формирование стоп-листа (`GET /api/stoplist`)

### Дополнительно
- **Горячие предложения** (`GET /api/hot`) — приоритет блюда растёт
  с уменьшением срока годности ингредиентов, учитывает количество в составе
  и «уникальность» использования продукта.
- **Авто-списание просрочки** — тикер 15 с → `CleanupExpired`.
- **Аналитика списаний** (`GET /api/analytics`) — по заказам и по истечении.
- **Статистика дефицитных ингредиентов** — из причин отказов заказов.
- **Прогноз стоп-листа** (`GET /api/forecast`) — эвристика по остаткам.
- **WebSocket** (`/ws?token=...`) — обновления в реальном времени.
- **Генератор событий** — эмуляция поставок (60 с) и заказов (8 с).
- **Prometheus-метрики** — `/metrics` на `127.0.0.1:9090`.
- **Роли** `waiter` / `storekeeper` / `admin`, JWT-аутентификация.
- **CORS** и **CSP** по whitelist.

## Демо-пользователи

Создаются автоматически при первом запуске (`seedUsers`):

|  Логин   |  Пароль     |   Роль      |                  Что может                    |
|----------|-----------  |-------------|-----------------------------------------------|
| `waiter` | `waiter123` |   `waiter`  | читать всё, создавать заказы                  |
| `keeper` | `keeper123` |`storekeeper`| читать всё, принимать поставки                |
| `manager`| `manager123`|  `manager`  | читать всё, заказы, поставки (менеджер смены) |
| `admin`  | `admin123`  |   `admin`   | читать всё, заказы, поставки, просмотр журнала аудита |

## Требования

- Go 1.21+
- Docker + Docker Compose (для PostgreSQL и pgAdmin)
- `psql` (для применения миграций)
- Интернет нужен только один раз — чтобы скачать вендорные JS-файлы
  (см. шаг 4). После этого фронт работает офлайн.


## Запуск

### 1. Скопируйте содержимое шаблона .env.example и вставьте его в .env.

```bash
cp .env.example .env
```

### Замените в .env JWT_SECRET (сгенерируйте его, используя команду openssl rand -base64 48)

### 2. Поднимите контейнеры и подключите pgAdmin к БД

```bash
docker-compose up -d
docker-compose ps
```

### Подключение pgAdmin к БД

1. Откройте http://localhost:5050 - войдите со своим логином и паролем.
2. В дереве слева правый клик на Servers - Register - Server.
3. General - Name: restaurant (любое имя).
4. Connection:
  Host name/address: postgres (имя сервиса в compose-сети).
  Если pgAdmin установлен локально (не в Docker) - в поле Host укажите localhost, а не postgres
  Port: 5433.
  Maintenance database: restaurant_stock.
  Username: resto.
  Password: resto.
  Нажмите на галочку Save password.
5. Нажмите кнопку Save.

### 3. Миграции

```bash
export DATABASE_URL="postgres://resto:resto@localhost:5433/restaurant_stock?sslmode=disable"
for f in backend/migrations/*.sql; do
  psql "$DATABASE_URL" -f "$f"
done
```

**Альтернативный способ через docker exec (без psql на хосте):**

```bash
export DATABASE_URL="postgres://resto:resto@localhost:5433/restaurant_stock?sslmode=disable"
for f in backend/migrations/*.sql; do
  echo ">>> applying $f"
  docker compose exec -T postgres psql -U resto -d restaurant_stock -f - < "$f"
done
```

### Посмотреть список таблиц:

```bash
psql "$DATABASE_URL" -c "\dt"
```

**Альтернативный способ через docker exec (без psql на хосте):**

```bash
docker compose exec postgres psql -U resto -d restaurant_stock -c "\dt"
```

### 4. Один раз скачайте вендорные файлы фронтенда

```bash
cd backend/public
mkdir -p vendor
curl -fsSL https://unpkg.com/react@18/umd/react.production.min.js        -o vendor/react.production.min.js
curl -fsSL https://unpkg.com/react-dom@18/umd/react-dom.production.min.js -o vendor/react-dom.production.min.js
curl -fsSL https://unpkg.com/@babel/standalone/babel.min.js             -o vendor/babel.min.js
ls -la vendor/
```

### 5. Запустите Backend

```bash
cd backend
go mod tidy
go run . # Либо так: CGO_ENABLED=0 go run .
```
### Для выполнения SQL-запросов можнете подключиться к БД через docker compose exec

```bash
docker compose exec postgres psql -U resto -d restaurant_stock -c "

"
```

**Ожидаемый вывод в логе:**

2026/12/18 12:00:00 metrics listening on 127.0.0.1:9090
2026/12/18 12:00:00 http listening on :8080

### 6. Откройте приложение

Приложение: http://localhost:8080, введите логин и пароль
pgAdmin: http://localhost:5050
Сервер метрик Prometheus (только локально): http://127.0.0.1:9090/metrics
