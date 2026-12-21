<p align="center">
  <img src="frontend-v2/public/logo.svg" width="92" height="92" alt="">
</p>
<h1 align="center">Singularity MDM</h1>
<p align="center"><strong>Управление Android и Windows на своём сервере</strong></p>
<p align="center">
  <a href="#start">Быстрый старт</a> ·
  <a href="#devices">Первое устройство</a> ·
  <a href="https://github.com/Intteger157/singularity-mdm-agent-windows">Windows-агент</a> ·
  <a href="deploy/README.md">Развёртывание</a>
</p>

В одной веб-консоли можно зарегистрировать устройство, назначить ему конфигурацию, установить приложения и проверить результат по журналу команд. Сервер на Go обслуживает обе платформы. Для запуска достаточно Docker Compose.

| | Android | Windows |
|---|---|---|
| **Регистрация** | QR-код и совместимый лаунчер | Autopilot или установщик MSI |
| **Настройка** | Режим киоска, рабочий стол, приложения и файлы | Политики, реестр, приложения и файлы |
| **Поддержка** | Инвентаризация, журналы и интеграция с aPuppet | Инвентаризация, терминал, процессы и файловый менеджер |

<a id="start"></a>
## Быстрый старт

Для нового локального стенда понадобятся **Docker Compose v2**, **Bash** и **OpenSSL**. Пример рассчитан на пустую PostgreSQL. Для переноса действующей установки сначала прочитайте [заметки по миграции](deploy/README.md#upgrade).

```bash
git clone https://github.com/Intteger157/singularity-mdm.git
cd singularity-mdm/deploy
bash init-env.sh
docker compose build
docker compose up -d --wait postgresql
```

Скрипт создаёт локальный `.env` со случайными ключами. Задайте пароль первого администратора длиной от 12 до 128 байт. При вводе символы скрыты.

```bash
read -rsp 'Пароль admin: ' HMDM_BOOTSTRAP_ADMIN_PASSWORD && echo
export HMDM_BOOTSTRAP_ADMIN_PASSWORD
docker compose run --rm -e HMDM_BOOTSTRAP_ADMIN_PASSWORD server-windows db-bootstrap
unset HMDM_BOOTSTRAP_ADMIN_PASSWORD
```

После успешной инициализации запустите остальные сервисы.

```bash
docker compose up -d --wait
curl -fsS http://localhost:8080/rest/windows/health
```

Откройте **[localhost:8080](http://localhost:8080)** и войдите под именем `admin` с заданным паролем. Для повторного запуска достаточно `docker compose up -d` из каталога `deploy`.

<a id="devices"></a>
## Первое устройство

Локальный стенд доступен только на этом компьютере. Перед регистрацией реального устройства задайте [доступный ему HTTPS-адрес](deploy/README.md#network).

**Windows** · Откройте раздел устройств Windows и нажмите **Добавить устройство**. Скопируйте команду в PowerShell в корне [репозитория агента](https://github.com/Intteger157/singularity-mdm-agent-windows). Для ручной установки используйте MSI регистрации. Для Autopilot загрузите EXE в раздел регистрации.

**Android** · Загрузите подписанный APK совместимого лаунчера в каталог приложений. Назначьте его основным приложением конфигурации и сформируйте QR-код. Для Headwind Launcher укажите компонент `com.hmdm.launcher.AdminReceiver`. APK и ключи подписи поставляются отдельно.

В карточке устройства проверьте время последней синхронизации, версию клиента и назначенную конфигурацию.

## Как устроена платформа

```mermaid
flowchart LR
    Browser[Браузер] --> N[nginx]
    N --> UI[React · TypeScript]
    Android[Android] --> N
    Windows[Windows] --> N
    N --> API[Go API]
    API --> DB[(PostgreSQL)]
    API --> Files[Приложения и файлы]
    API -.-> Broker[MQTT]
    Broker -.-> Android
```

| Каталог | Содержимое |
|---|---|
| [server-windows](server-windows) | Общий Go API, миграции PostgreSQL, фоновые задачи и тесты совместимости |
| [frontend-v2](frontend-v2/README.md) | Консоль на React и Vite с русским и английским интерфейсом |
| [deploy](deploy/README.md) | Docker Compose, nginx и опциональный брокер Mosquitto |

## Разработка

Для локальной сборки нужны Go из [go.mod](server-windows/go.mod) и Node.js 22.12+ с npm. Каждая команда запускается из корня проекта.

```bash
(cd server-windows && go test ./... && go build .)
(cd frontend-v2 && npm ci && npm run build && npm run lint)
```

Для интеграционных тестов задайте `HMDM_TEST_DATABASE_URL` в формате `host=… user=… dbname=…`. Используйте отдельную тестовую PostgreSQL. Тесты пересоздают свои схемы.

## Происхождение проекта

Singularity MDM основан на [Headwind MDM](https://h-mdm.com). Серверный API перенесён с Java на Go с сохранением совместимости с клиентами и существующей схемой БД. [Реестр маршрутов](deploy/ROUTE-MIGRATION.md) описывает этапы переноса.

[Apache License 2.0](LICENSE) · [Уведомления об авторских правах](NOTICE)
