# Реестр маршрутов миграции Java → Go

Исторический реестр переноса API Headwind MDM. В текущем Compose все маршруты обслуживает Go. Описания промежуточных этапов относятся к исходному проекту. Для установленной системы перед переключением сверяйте фактический WAR, настройки Tomcat, `deploy/nginx/local.override.conf` и внешний reverse proxy. Пути Java указаны для корневого контекста Tomcat. Если старые Android-лаунчеры настроены с префиксом проекта, сохраняйте его на внешнем адресе.

## Порядок переноса

| Этап | Маршруты и зависимости | Состояние |
| --- | --- | --- |
| 1. Вход в консоль | `POST /rest/public/jwt/login` | Go зарегистрирует маршрут при `GO_CONSOLE_LOGIN_ENABLED=true`. Штатный nginx направляет запрос в Java. Реализация проверена локально с PostgreSQL. |
| 2. Сессия консоли | `GET/PUT /rest/private/users/current` | Профиль и смена пароля реализованы в Go для JWT за `GO_CONSOLE_LOGIN_ENABLED=true` и проверены с PostgreSQL. Штатный nginx направляет запросы в Java. Java-сессии с cookie и аудит входа и смены пароля предстоит перенести. |
| 3. Android sync | `GET/POST /rest/public/sync/configuration/{deviceId}`, `POST /rest/public/sync/info`, `POST /rest/public/sync/applicationSettings/{deviceId}` | Все четыре маршрута реализованы в Go и проверены на тестовой схеме PostgreSQL. Телеметрия и загрузка настроек приложений используют `GO_ANDROID_SYNC_ENABLED=true`, выдача конфигурации и регистрация используют `GO_ANDROID_CONFIGURATION_ENABLED=true`. Штатный nginx направляет запросы в Java. |
| 4. Android push и файлы | Опрос уведомлений, MQTT, `/files/*` | Go поддерживает периодический опрос, long polling и выдачу файлов. Для отдельного MQTT-брокера используйте Compose-оверлей. Режим Go также использует очередь MQTT в PostgreSQL. |
| 5. Android-плагины и консоль | Подтверждения команд, расширенная телеметрия, логи, ребрендинг и остальные маршруты | Публичные маршруты плагинов, часть закрытых API и ребрендинг реализованы в Go за флагами. Штатный nginx направляет их в Java. |
| 6. Остальные API | Загрузка APK, приложения, организации, сессии, почта, сводка, подтверждения сообщений, Swagger и каталог обновлений | 26 обработчиков и ответ `410 Gone` для устаревшей выдачи файлов зарегистрированы в Go за `GO_LEGACY_FINAL_ENABLED=true`. |
| 7. Обновление установленной системы | Android и Windows на копии базы и файлов, затем проверка на установленных клиентах | Стендовый режим Go запускается без Java. Проверить реальные клиенты и откат. |

При каждом переносе обновляйте обе записи маршрута, если он реализован в Java и Go, и указывайте, куда его направляет штатный nginx. Сверяйте метод, URL, параметры, заголовки, HTTP-статус и тело ответа, авторизацию и изменения в БД. На копии данных используйте отдельные устройства или возвращайте исходное состояние между прогонами маршрутов с записью. При проверке переключения держите один активный обработчик для каждого запроса и проверяйте возврат на Java, пока она поддерживается.

## Маршрутизация nginx

Источник [deploy/nginx/default.conf](nginx/default.conf). Точное совпадение имеет приоритет перед префиксом.

| Тип | Путь | Сервис |
| --- | --- | --- |
| Точный | `/api/windows/enroll`, `/rest/windows/enroll` | Go `server-windows:8082` |
| Префикс | `/api/public/`, `/api/windows/`, `/rest/windows/` | Go |
| Префикс | `/api/terminal/`, `/api/taskmgr/`, `/api/filexplorer/` | Go, WebSocket |
| Префикс | `/rest/android/`, `/api/android/` | Go, консоль Android |
| Префикс | `/rest/sso/`, `/api/sso/`, `/rest/auth/`, `/api/auth/` | Go |
| Префикс | `/storage/` | Go |
| Префикс | `/rest/`, `/files/` | Java `hmdm:8080` |
| Остальные пути | `/` | `frontend-v2:80`, [SPA fallback](../frontend-v2/nginx.conf) |

В стендовом режиме Go nginx также направляет `/rest/` и `/files/` в `server-windows:8082`.

Оба метода `/rest/private/users/current` принимают JWT в `Authorization: Bearer …` и выданный Go `JSESSIONID`. `PUT` меняет пароль, обновляет `users.authtoken` и сбрасывает `passwordresettoken`. Сессия со старым токеном завершается, в консоль можно войти с новым паролем. JSON профиля не содержит секретов пользователя. На системах с включённым плагином аудита оставьте `PUT` и вход на Java, если ваш процесс требует записей аудита со структурой Java.

Для перенаправляемых маршрутов перенесите ограничения из Tomcat `ROOT.xml`. `device.allowed.address` соответствует `GO_LEGACY_DEVICE_ALLOWED_IPS`, `ui.allowed.address` — `GO_LEGACY_CONSOLE_ALLOWED_IPS`, `proxy.addresses` — `GO_LEGACY_TRUSTED_PROXIES`, `proxy.ip.header` — `GO_LEGACY_CLIENT_IP_HEADER` (по умолчанию `X-Real-IP`). Заголовок учитывается только от явно доверенного прокси. Проверьте адрес backend-соединения от gateway и убедитесь, что gateway выставляет заголовок сам.

`GET /rest/public/name` используется проверкой здоровья Java. `GET /rest/windows/health` используется проверкой здоровья Go. Оба адреса заданы в Docker Compose. При удалении Java нужно также скорректировать зависимости запуска gateway.

## Контракт Android-лаунчера

Источник `ServerService.java`. В таблице опущен префикс проекта. Название переменной пути `{number}` соответствует номеру устройства.

| Метод | Путь | Проверка при переносе |
| --- | --- | --- |
| GET | `/rest/public/sync/configuration/{number}` | Конфигурация уже записанного устройства, создание по запросу при допустимых настройках, переход со старого номера. |
| POST | `/rest/public/sync/configuration/{number}` | Регистрация, параметры enrollment, подпись ответа. |
| POST | `/rest/public/sync/info` | Телеметрия, `lastupdate`, внешний IP, переход со старого номера, статусы приложений и файлов, история геолокации. |
| POST | `/rest/public/sync/applicationSettings/{number}` | Серверный маршрут. Слияние по пакету, имени и `lastUpdate`, поиск только по текущему номеру, сохранение общих и клиентских приложений. |
| GET | `/rest/notifications/device/{number}` | Периодический опрос. Go читает ту же очередь PostgreSQL, что и Java. |
| GET | `/rest/notification/polling/{number}` | Long polling, подпись, тайм-аут и доставка команды. |
| GET | `/rest/plugins/devicelog/log/rules/{number}` | Правила сбора логов. |
| POST | `/rest/plugins/devicelog/log/list/{number}` | Отправка логов. |
| PUT | `/rest/plugins/deviceinfo/deviceinfo/public/{number}` | Отправка расширенной информации. |
| PUT | `/rest/plugins/devicelocations/public/update/{number}` | Клиентская декларация. В исходниках этой ветки найдена только декларация Retrofit. Проверить фактический WAR и использование в установленных APK. |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/device/{number}` | Настройки расширенной информации. |
| POST | `/rest/plugins/devicereset/public/{number}` | Подтверждение сброса. |
| POST | `/rest/plugins/devicereset/public/reboot/{number}` | Подтверждение перезагрузки. |
| POST | `/rest/plugins/devicereset/public/password/{number}` | Подтверждение смены пароля устройства. |
| POST | `/rest/plugins/deviceremote/public/launch/{number}` | Запуск удалённого управления. |
| POST | `/rest/plugins/deviceremote/public/stop/{number}` | Остановка удалённого управления. |
| GET | `/rest/plugins/deviceremote/public/session/{number}` | aPuppet читает параметры активной сессии. |
| POST | `/rest/plugins/deviceremote/public/status/{number}` | aPuppet сообщает состояние сессии. |
| GET | `/files/*` и URL из конфигурации | Загрузка существующих APK и файлов. Учитывать каталог файлов из действующего `ROOT.xml`. |

Для `POST /rest/public/sync/info` Go поддерживает текущий и старый номер, создание устройства у единственного клиента при включённом `createNewDevices`, `info`/`infojson`, `lastupdate`, `enrolltime`, `imeiupdatets`, `publicip` и `custom1`–`custom3`. Ответ сохраняет оболочку Java и `X-IP-Address`. Статусы приложений и файлов обновляются в `devicestatuses`. При наличии таблиц плагина координаты попадают в последнюю позицию и историю с источником `sync`. Очистка записей истории старше 90 дней пока выполняется Java. В исходниках нет подписчиков на событие изменения заряда. Перед переключением сверьте маршрут на копии действующей базы с установленным лаунчером. `SyncResource`, `DeviceStatusService`, `DeviceLocationDAO`

`GET/POST /rest/public/sync/configuration/{deviceId}` поддерживают текущий и старый номер, IMEI и серийный номер. `GET` может создать устройство у единственного клиента при включённом `createNewDevices`. `POST` учитывает ключ конфигурации из QR, клиента, группы, лимит устройств и настройку защиты от повторной регистрации. Go выставляет `X-IP-Address`, выбирает APK по `X-CPU-Arch` и подписывает JSON `data` в `X-Response-Signature`. Поля сброса и удалённого управления читаются из существующих таблиц плагинов. [Обработчик Go](../server-windows/internal/handlers/android_sync_configuration.go), `Проверка подписи в лаунчере`

Для проверки Go-конфигурации перенесите настройки из действующего Tomcat `ROOT.xml` в локальный `deploy/.env`. Требуются `GO_ANDROID_BASE_URL` (`base.url`) и `GO_ANDROID_HASH_SECRET` (`hash.secret`). Скопируйте `secure.enrollment` в `GO_ANDROID_SECURE_ENROLLMENT` и `prevent.duplicate.enrollment` в `GO_ANDROID_PREVENT_DUPLICATE_ENROLLMENT`. При ребрендинге перенесите `rebranding.mobile.name` и `rebranding.vendor.name` в `GO_ANDROID_APP_NAME` и `GO_ANDROID_VENDOR`. Для переключения на стенде направьте только эти два метода к Go с `GO_ANDROID_CONFIGURATION_ENABLED=true`, сохранив внешний URL и прокси-заголовки. Проверьте выдачу конфигурации на установленном лаунчере и регистрацию нового устройства по QR. URL файлов и подтверждения плагинов пока обслуживает Java.

Для проверки периодического опроса включите `GO_ANDROID_NOTIFICATION_POLLING_ENABLED=true` и направьте на Go только `GET /rest/notifications/device/{number}`. Штатный nginx направляет его в Java. Go возвращает команды из `pushmessages` в порядке постановки, отмечает их в `pendingpushes` и возвращает `data: []` для пустой очереди. Текущий номер имеет приоритет при совпадении со старым номером другого устройства. Как и Java, периодический опрос не требует подписи. Отправьте команду через Java на стенде, проверьте получение на лаунчере и статус доставки в базе. [Обработчик Go](../server-windows/internal/handlers/android_notifications.go), `Очередь Java`

Для long polling включите `GO_ANDROID_LONG_POLLING_ENABLED=true` и скопируйте `polling.timeout` в `GO_ANDROID_POLLING_TIMEOUT_SECONDS` (по умолчанию 60 секунд). Тайм-аут gateway должен превышать ожидание Go, а тайм-аут Go должен быть меньше тайм-аута лаунчера. Подпись в режиме secure enrollment учитывает декодированный путь Java servlet. Если gateway снимает префикс контекста, перенесите его в `GO_ANDROID_LEGACY_CONTEXT_PATH`, например `/mdm`. В Java активный запрос получает команды через память процесса, а без такого запроса отправитель пишет в PostgreSQL. Направьте все новые long-poll запросы тестового устройства в Go и дождитесь завершения старых Java-запросов перед проверкой. Go проверяет очередь раз в секунду и откатывает отметку о доставке при обнаруженном сбое записи ответа. Проверьте нагрузку на базе с ожидаемым числом одновременных запросов. [Обработчик Go](../server-windows/internal/handlers/android_long_poll.go), `Отправитель Java`

Для `/files/*` включите `GO_ANDROID_FILES_ENABLED=true` и укажите в `GO_ANDROID_FILES_HOST_DIR` каталог на хосте, смонтированный в действующий `files.directory` Java. По умолчанию используется `./volumes/files`. Для старой раскладки проверьте `./volumes/work/files`. Compose монтирует его в Go только для чтения. Сохраняйте внешний URL и проверяйте APK для регистрации по QR, скачивание с подписью и продолжение загрузки. Go выдаёт диапазоны с включённой правой границей по HTTP, основной APK может скачиваться без подписи. [Обработчик Go](../server-windows/internal/handlers/android_legacy_files.go)

Включите `GO_ANDROID_PUBLIC_PLUGINS_ENABLED=true` для семи публичных маршрутов плагинов из таблицы Go. Подтверждение очищает только соответствующее поле команды в существующей записи. Device log и device info учитывают подключение плагина для клиента. Go сохраняет логи до ответа, пропускает пакеты без зарегистрированного приложения и выбирает приложение клиента при совпадении с общим пакетом. Расширенная телеметрия записывается в таблицы device info, координаты попадают в историю с источником `deviceinfo`. Фоновые задачи очистки пока выполняет Java.

Для `GET /rest/public/name` включите `GO_LEGACY_PUBLIC_NAME_ENABLED=true`. Перенесите `rebranding.name`, `rebranding.vendor.name`, `rebranding.vendor.link`, `rebranding.signup.link` и `rebranding.terms.link` в `GO_LEGACY_PUBLIC_NAME`, `GO_ANDROID_VENDOR`, `GO_LEGACY_VENDOR_LINK`, `GO_LEGACY_SIGNUP_LINK` и `GO_LEGACY_TERMS_LINK` соответственно. Java healthcheck нужно оставить на Java, пока этот контейнер входит в Compose. Если в Tomcat включён `strict.transport.security`, сохраните HSTS на внешнем proxy или включите `GO_LEGACY_HSTS_ENABLED=true` для этой партии маршрутов.

Для `GET /rest/public/logo` включите `GO_LEGACY_PUBLIC_LOGO_ENABLED=true`. Для своего PNG укажите в `GO_LEGACY_PUBLIC_LOGO_PATH` путь к файлу внутри контейнера, например `/opt/hmdm/android-files/brand.png` на уже смонтированном томе. При пустом пути Go возвращает прежний редирект `307` на `../images/logo.png`. Проверьте доступность файла по адресу редиректа в конфигурации вашего gateway.

Для MQTT сохраните внешний адрес и TCP-порт 31000 из текущего Compose, учетные данные, темы, QoS и переподключение. Для установленного Android-клиента проверьте получение конфигурации, отправку телеметрии, загрузку APK и push после обновления. Новый клиент дополнительно должен зарегистрироваться по QR.

### Внешний транспорт Android Remote

Для четырёх маршрутов `/rest/plugins/deviceremote/public/` включите `GO_ANDROID_REMOTE_PUBLIC_ENABLED=true` и проверьте их через gateway на том же внешнем адресе. Go обслуживает существующие сессии в таблицах Java. Подтверждения ищут текущий номер из пути, с резервным поиском по `deviceId` из JSON. Запросы с устаревшим `sessionId` возвращают `Session mismatch`, как ожидает aPuppet, без вывода идентификаторов комнат. Выдача активной сессии сохраняет контракт установленного aPuppet, который передаёт номер устройства и получает ID и PIN без JWT. Перед переключением проверьте ограничение доступа к этим маршрутам через `GO_LEGACY_DEVICE_ALLOWED_IPS` или внешний gateway.

Для пяти закрытых маршрутов включите `GO_ANDROID_CONSOLE_PLUGINS_ENABLED=true`. Направьте в Go только `GET/PUT /rest/plugins/deviceremote/private/settings`, `GET /rest/plugins/deviceremote/private/status/{deviceId}`, `GET /rest/plugins/devicereset/private/status/{deviceId}` и `GET /rest/plugins/deviceinfo/deviceinfo-plugin-settings/private`. Требуется Java JWT в `Authorization: Bearer …`, действующий токен пользователя в общей БД и включённый плагин у клиента. Для Remote и Reset проверяется разрешение роли и принадлежность устройства клиенту. Запуск и остановка сессии доступны в Go при `GO_LEGACY_TRANSITION_ENABLED=true`. Штатный nginx направляет эти запросы в Java. Для `JSESSIONID` сохраняйте Java-маршрутизацию до переноса сессий.

Android-агент удалённого управления обращается к настроенному Janus через `POST /janus`, `GET/POST /janus/{session}` и `POST /janus/{session}/{handle}`. Это отдельный сервис. Сохраняйте выданные клиентам URL и проверяйте запуск сессии после миграции. `JanusServerApi.java`

## Поиск и списки в консоли

Для проверки десяти маршрутов из группы «Поиск в консоли» включите `GO_LEGACY_CONSOLE_LOOKUPS_ENABLED=true`. Скопируйте `base.url` из Java в `GO_ANDROID_BASE_URL`, чтобы сохранить поле `baseUrl` в поиске конфигураций. Перенаправьте только методы и пути из этой группы. Для сессий с `JSESSIONID` сохраняйте Java-маршрутизацию.

Для проверки двадцати маршрутов из группы «Каталог и настройки» включите `GO_LEGACY_CONSOLE_CATALOG_ENABLED=true`. Если в Tomcat задан другой `role.orgadmin.id`, перенесите его в `GO_LEGACY_ORG_ADMIN_ROLE_ID` (по умолчанию 2). Сохраняйте маршрутизацию в Java для сессий с `JSESSIONID`. В остальном переключайте точные методы и пути из этой группы.

Каталог использует таблицы приложений и конфигураций из Java и функцию PostgreSQL `mdm_app_version_comparison_index`. Карточки приложений доступны своему клиенту, для общих приложений и суперадминистратору. Повторная отметка подсказки идемпотентна. Отключение подсказок фиксирует все их типы в одной транзакции.

С JWT проверьте списки и автодополнение под обычным пользователем с ограниченным доступом и под администратором. Поиск конфигураций возвращает поля политики и требует разрешение `configurations`. Список и автодополнение конфигураций возвращают только `id` и `name`. Фильтр для автодополнения передаётся текстовым телом POST. Поиск устройств возвращает до 10 совпадений по номеру и IMEI и учитывает доступ к группам. Иконки ограничены клиентом. [Обработчики Go](../server-windows/internal/handlers/legacy_console_lookups.go)

## Администрирование и плагины

Для проверки 50 маршрутов включите `GO_LEGACY_CONSOLE_ADMIN_ENABLED=true`. Переключайте методы и пути из группы «Консоль и плагины». Закрытые запросы используют Java JWT, таблицы ролей, ограничения IP и права пользователя на группы и конфигурации. Сессии с `JSESSIONID` обслуживает Java.

Каталог файлов использует прежний `base.url` в `GO_ANDROID_BASE_URL` и каталог Java `files.directory` через `GO_ANDROID_FILES_HOST_DIR`. Поиск файлов ограничен текущей организацией. Связи файлов с конфигурациями учитывают права пользователя на конфигурации.

Публичный `POST /rest/plugins/deviceinventory/public/upload` использует прежний `hash.secret` в `GO_ANDROID_HASH_SECRET` и принимает текущий или предыдущий номер устройства. Расписание push и брокер MQTT пока обслуживает Java. Сохранение расписания записывает совместимые битовые маски в общую БД. При изменении списка отключённых плагинов в Go обновите кеш плагинов Java перезапуском тестового экземпляра перед проверкой поведения Java.

Аудит успешных изменений групп, оформления, языка, настроек ролей и плагинов пишет записи в `plugin_audit_log` при активном плагине. Для проверки переключения сопоставьте содержимое CSV и часовой пояс с Java, затем проверьте загрузку инвентаризации со старого Android-лаунчера.

## Команды Android, конфигурации и файлы

Флаг `GO_LEGACY_TRANSITION_ENABLED=true` регистрирует 50 маршрутов из группы «Команды, конфигурации и файлы». Для переключения на стенде направьте на Go выбранные пары «метод + путь». Штатный nginx продолжает направлять их в Java. Закрытые API требуют Java JWT и учитывают права на организацию, устройства, группы и конфигурации.

Go записывает команды в общую очередь `pushmessages` / `pendingpushes` в транзакции с изменением состояния. Для устройств с MQTT задайте `GO_ANDROID_MQTT_URL`, `GO_ANDROID_MQTT_USER` и `GO_ANDROID_MQTT_PASSWORD`. Go публикует с QoS 2 после фиксации транзакции и использует старый номер устройства до подтверждения переименования. При отключённом брокере команда остаётся доступной через HTTP polling. На двухконтейнерном стенде MQTT-брокер и расписание push обслуживает Java. Для устройств с long polling переведите новые запросы на Go и дождитесь завершения активных Java-запросов.

Для записи файлов используйте тот же каталог `files.directory` с правом записи в `GO_LEGACY_FILE_WRITE_DIR`. В Compose укажите одинаковый путь на хосте в `GO_LEGACY_FILE_WRITE_HOST_DIR` и `GO_ANDROID_FILES_HOST_DIR`. По умолчанию оба используют `./volumes/files`. Переключайте загрузку `/web-ui-files/raw` вместе с `/web-ui-files/update`. Обе операции используют временные файлы текущего пользователя. Завершите начатые загрузки перед переключением или откатом. Для видео перенесите `video.directory` в `GO_LEGACY_VIDEO_HOST_DIR`. Право загрузки видео есть у суперадминистратора. В ответе Go возвращает зарегистрированный адрес `/rest/videos/{fileName}`.

Для QR укажите прежний `base.url` и контекст Tomcat. Подготовьте сохранённые `applicationversions.apkhash` для удалённых APK. Go вычисляет отсутствующий хеш при доступе к локальному APK в `GO_ANDROID_FILES_DIR`. На стенде проверьте QR-регистрацию нового Android-устройства и доставку команд на установленный лаунчер. Этап 6 включает проверку Windows и откат.

При редактировании устройства и конфигурации пересчёт статусов приложений и файлов выполняется при следующей синхронизации лаунчера. Аудит успешных операций записывает идентификаторы без паролей и содержимого команд. Джобы очистки, расписание push и аудит неуспешных запросов сохраняются в Java на этапе совместной работы.

## Заключительный этап переноса API

- Включайте `GO_LEGACY_FINAL_ENABLED` на копии действующей базы. Вместе переключайте `POST /rest/private/web-ui-files`, сохранение Android-приложений и версий, чтение временного файла и обновление обычных файлов. Сначала завершите начатые загрузки через Java. Go выдаёт временные токены, привязанные к пользователю и клиенту. APK и XAPK проверяются по бинарному манифесту APK. Для метки, заданной через Android-ресурс, Go возвращает имя пакета. Загрузка с тем же именем и другим содержимым возвращает ошибку.
- JWT от Java продолжает работать при общем `JWT_SECRET`, неизменном логине и том же `users.authtoken`. При переключении браузерных сессий нужен повторный вход. Java и Go хранят `JSESSIONID` в разных процессах. Go-сессии завершаются после перезапуска, выхода или смены токена пользователя. Для Java-режима шифрования пароля передайте DER-ключ PKCS#8 через `GO_LEGACY_RSA_KEY_PATH` и отдельное монтирование только для чтения. Системы с включённой Java 2FA или сторонним Java-провайдером входа должны сохранять соответствующий вход на Java до проверки или переноса этой функции.
- Для почтовых API настройте SMTP и публичный `GO_ANDROID_BASE_URL`. Повторно используемые ссылки из `users.passwordresettoken` расходуются при успешной смене пароля. Подтверждение регистрации действует 24 часа. Саморегистрация включается отдельно через `GO_LEGACY_SIGNUP_ENABLED`. При необходимости передайте исходные ID конфигураций, лимиты и `локализованные HTML-шаблоны Tomcat`. React принимает ссылки `/#/passwordReset/…` и `/#/signupComplete/…` и проверяет их через существующие API. Для продолжения действующей рассылки перенесите `настройки Mailchimp`. Исключите URL с токенами из журналов внешнего прокси.
- Подтверждение сообщения со старого клиента содержит числовой ID без подписи. Для Go передайте сети устройств через `GO_LEGACY_MESSAGE_RECEIPT_ALLOWED_IPS` и настройте доверие к прокси. Повторный ответ со статусом ниже текущего принимается без изменения статуса. Для файлов устройств сохраняйте настроенные URL `/files/*`. Устаревший `/rest/public/files/{filePath}` в Go отвечает `410 Gone`.
- `GET /rest/private/update/check` и `POST /rest/private/update` используют предварительно проверенный каталог APK. Смонтируйте его только для чтения и задайте `GO_LEGACY_UPDATE_CATALOG_DIR`. В `manifest.json` укажите массив записей вида `{"pkg":"com.example.app","version":"2.1","file":"example-2.1.apk","sha256":"<64 символа hex>"}`. Go проверяет контрольную сумму, пакет и версию перед сохранением универсального APK. Обновление веб-панели выполняется сменой образа. Параметр Java `sendStats` не отправляет внешнюю телеметрию в Go.
- Swagger 2.0 в JSON и YAML показывает включённые legacy-маршруты Go, параметры пути и тип авторизации. Схемы DTO из аннотаций Java остаются в Java-спецификации.

## Переключение существующей установки

Порядок работ и сценарий обновления стенда с Android и Windows описаны в плане перехода на один Go-бэкенд.

1. Снимите согласованный бэкап PostgreSQL и каталогов `files.directory` и `video.directory`. Поднимите стенд на копии данных с прежними маршрутами. Зафиксируйте адрес API, контекст, секреты, порты и настройки MQTT, Janus и регистрации Windows из действующей установки.
2. Включите Go-обработчики на стенде. Сохраните адреса и префиксы, которыми пользуются установленные клиенты. Проверьте nginx и внешний proxy по разделам Android и Windows ниже и выше. Для Android нужны синхронизация, загрузка существующего APK, получение и подтверждение команды, удалённое управление и новая регистрация по QR. Для Windows нужны авторизация существующего агента, heartbeat, инвентаризация, команда, WebSocket и новая регистрация.
3. Проверьте откат через возврат маршрутов в Java и прежний broker. Для маршрутов с записью сначала остановите приём изменений, включая незавершённые загрузки. Убедитесь, что после возврата Java видит файлы и данные, которые сохранил Go.
4. Перед остановкой Java на рабочей установке подготовьте обновление схемы, отдельный MQTT-брокер со старым внешним портом и настройками доступа, фоновые задачи и очистку данных. Текущий Compose запускает Java для этих функций. После проверки снимите зависимость nginx от Java и переключите проверки здоровья. Сохраните действующий внешний Janus.

## Контракт Windows-агента

В перечне Go ниже маршруты Windows-агента сгруппированы по назначению. Сверяйте их с [HTTP-клиентом агента](https://github.com/Intteger157/singularity-mdm-agent-windows/blob/main/internal/api/client.go), [скриптом регистрации](../server-windows/internal/handlers/bootstrap.go) и [обработчиками команд](https://github.com/Intteger157/singularity-mdm-agent-windows/tree/main/internal/commands/). Сохраните адрес сервера, пути, аппаратный ID и действующие токены устройств. На существующем агенте проверьте обновление токена, check-in, инвентарь, команды, конфигурацию и скачивание пакетов. После перезапуска Go проверьте переподключение WebSocket для терминала, диспетчера задач и файлового менеджера.

Локально проверены запуск терминала и корректное завершение сессии при обрыве WebSocket. Проверка установленного агента после обновления сервера входит в этап 6. [Тесты терминала](https://github.com/Intteger157/singularity-mdm-agent-windows/blob/main/internal/terminal/terminal_integration_test.go)

## Маршруты Java

В таблице 181 пара «метод + путь», объявленная через JAX-RS. С учётом двух servlet-маршрутов и двух URL Swagger ниже в исходниках Java учтено 185 маршрутов. Go обслуживает 184 маршрута, один устаревший маршрут возвращает `410 Gone`. Маршрутов без решения осталось 0. Служебные методы классов и неявные `HEAD`/`OPTIONS` контейнера в подсчёт не входят. По умолчанию nginx направляет перечисленные маршруты в Java.

Дополнительные регистрации вне JAX-RS ресурсов этого репозитория:

| Метод | Путь | Реализация | Перенос в Go |
| --- | --- | --- | --- |
| GET | `/rest/notification/polling/{number}` | `LongPollingServlet` | Go за флагом, nginx → Java |
| GET | `/files/*` | `DownloadFilesServlet` | Go за флагом, nginx → Java |
| GET | `/rest/swagger.json` | Swagger `ApiListingResource`, зарегистрирован в `HMDMApplication` | `legacySwagger`, nginx → Java |
| GET | `/rest/swagger.yaml` | Swagger `ApiListingResource`, зарегистрирован в `HMDMApplication` | `legacySwagger`, nginx → Java |

| Метод | Путь | Обработчик Java | Перенос в Go |
| --- | --- | --- | --- |
| DELETE | `/rest/private/applications/{id}` | `ApplicationResource.removeApplication` | `LegacyFileWrites.DeleteApplication`, nginx → Java |
| GET | `/rest/private/applications/{id}` | `ApplicationResource.getApplication` | Go за флагом, nginx → Java |
| GET | `/rest/private/applications/{id}/versions` | `ApplicationResource.getAllApplicationVersions` | Go за флагом, nginx → Java |
| GET | `/rest/private/applications/admin/common/{id}` | `ApplicationResource.turnApplicationIntoCommon` | `LegacyFileWrites.MakeApplicationCommon`, nginx → Java |
| GET | `/rest/private/applications/admin/search` | `ApplicationResource.getAllAdminApplications` | Go за флагом, nginx → Java |
| GET | `/rest/private/applications/admin/search/{value}` | `ApplicationResource.searchAdminApplications` | Go за флагом, nginx → Java |
| PUT | `/rest/private/applications/android` | `ApplicationResource.updateApplication` | `LegacyFileWrites.SaveAndroidApplication`, nginx → Java |
| POST | `/rest/private/applications/autocomplete` | `ApplicationResource.getApplicationsForAutocomplete` | Go за флагом, nginx → Java |
| POST | `/rest/private/applications/configurations` | `ApplicationResource.updateApplicationConfigurations` | `LegacyAndroidCommands.SaveApplicationLinks`, nginx → Java |
| GET | `/rest/private/applications/configurations/{id}` | `ApplicationResource.getApplicationConfigurations` | Go за флагом, nginx → Java |
| GET | `/rest/private/applications/search` | `ApplicationResource.getAllApplications` | Go за флагом, nginx → Java |
| GET | `/rest/private/applications/search/{value}` | `ApplicationResource.searchApplications` | Go за флагом, nginx → Java |
| PUT | `/rest/private/applications/validatePkg` | `ApplicationResource.validateApplication` | Go за флагом, nginx → Java |
| GET | `/rest/private/applications/version/{id}/configurations` | `ApplicationResource.getApplicationVersionConfigurations` | Go за флагом, nginx → Java |
| POST | `/rest/private/applications/version/configurations` | `ApplicationResource.updateApplicationVersionConfigurations` | `LegacyAndroidCommands.SaveApplicationLinks`, nginx → Java |
| PUT | `/rest/private/applications/versions` | `ApplicationResource.updateApplicationVersion` | `LegacyFileWrites.SaveAndroidVersion`, nginx → Java |
| DELETE | `/rest/private/applications/versions/{id}` | `ApplicationResource.removeApplicationVersion` | `LegacyFileWrites.DeleteApplication`, nginx → Java |
| PUT | `/rest/private/applications/web` | `ApplicationResource.updateWebApplication` | `LegacySaveWebApplication`, nginx → Java |
| POST | `/rest/plugins/audit/private/log/search` | `AuditResource.getLogs` | Go за флагом, nginx → Java |
| POST | `/rest/public/auth/login` | `AuthResource.login` | `LegacySessions.Login`, nginx → Java |
| POST | `/rest/public/auth/logout` | `AuthResource.logout` | `LegacySessions.Logout`, nginx → Java |
| GET | `/rest/public/auth/options` | `AuthResource.options` | `LegacySessions.Options`, nginx → Java |
| POST | `/rest/private/config-files` | `ConfigurationFileResource.uploadConfigurationFile` | `LegacyFileWrites.DirectUpload`, nginx → Java |
| PUT | `/rest/private/configurations` | `ConfigurationResource.updateConfiguration` | `LegacyAndroidCommands.SaveConfiguration`, nginx → Java |
| DELETE | `/rest/private/configurations/{id}` | `ConfigurationResource.removeConfiguration` | `LegacyDeleteConfiguration`, nginx → Java |
| GET | `/rest/private/configurations/{id}` | `ConfigurationResource.getConfigurationById` | `LegacyConfigurationDetails`, nginx → Java |
| PUT | `/rest/private/configurations/application/upgrade` | `ConfigurationResource.upgradeConfiguration` | `LegacyUpgradeConfiguration`, nginx → Java |
| GET | `/rest/private/configurations/applications` | `ConfigurationResource.getAllApplications` | Go за флагом, nginx → Java |
| GET | `/rest/private/configurations/applications/{id}` | `ConfigurationResource.getConfigurationApplications` | Go за флагом, nginx → Java |
| POST | `/rest/private/configurations/autocomplete` | `ConfigurationResource.getConfigurations` | Go за флагом, nginx → Java |
| PUT | `/rest/private/configurations/copy` | `ConfigurationResource.copyConfiguration` | `LegacyCopyConfiguration`, nginx → Java |
| GET | `/rest/private/configurations/list` | `ConfigurationResource.getAllConfigurationNames` | Go за флагом, nginx → Java |
| GET | `/rest/private/configurations/search` | `ConfigurationResource.getAllConfigurations` | Go за флагом, nginx → Java |
| GET | `/rest/private/configurations/search/{value}` | `ConfigurationResource.searchConfigurations` | Go за флагом, nginx → Java |
| PUT | `/rest/private/customers` | `CustomerResource.updateCustomer` | `LegacyCustomerWrites.Save`, nginx → Java |
| DELETE | `/rest/private/customers/{id}` | `CustomerResource.removeCustomer` | `LegacyCustomerWrites.Delete`, nginx → Java |
| GET | `/rest/private/customers/{id}/edit` | `CustomerResource.getCustomerForUpdate` | Go за флагом, nginx → Java |
| GET | `/rest/private/customers/impersonate/{id}` | `CustomerResource.impersonateCustomer` | `LegacySessions.Impersonate`, nginx → Java |
| GET | `/rest/private/customers/prefix/{prefix}/used` | `CustomerResource.validatePrefix` | Go за флагом, nginx → Java |
| GET | `/rest/private/customers/search` | `CustomerResource.getAllCustomers` | Go за флагом, nginx → Java |
| POST | `/rest/private/customers/search` | `CustomerResource.searchCustomers` | Go за флагом, nginx → Java |
| GET | `/rest/private/customers/search/{value}` | `CustomerResource.searchCustomers` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/device/{deviceNumber}` | `DeviceInfoPluginSettingsResource.lookupDevices` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | `DeviceInfoPluginSettingsResource.getSettings` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | `DeviceInfoPluginSettingsResource.saveSettings` | `LegacyAndroidCommands.SaveDeviceInfoSettings`, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/{deviceNumber}` | `DeviceInfoResource.getDeviceDetailedInfo` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/export` | `DeviceInfoResource.exportDevices` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/search/device` | `DeviceInfoResource.lookupDevices` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/search/dynamic` | `DeviceInfoResource.getPhotos` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceinfo/deviceinfo/public/{deviceNumber}` | `DeviceInfoResource.saveDeviceInfo` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinventory/private/{deviceNumber}` | `DeviceInventoryResource.getInventory` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/deviceinventory/private/scan` | `DeviceInventoryResource.requestScanPost` | `LegacyAndroidCommands.InventoryScan`, nginx → Java |
| GET | `/rest/plugins/deviceinventory/private/scan/{deviceNumber}` | `DeviceInventoryResource.requestScan` | `LegacyAndroidCommands.InventoryScan`, nginx → Java |
| POST | `/rest/plugins/deviceinventory/public/upload` | `DeviceInventoryResource.uploadInventory` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/devicelocation/private/{deviceNumber}` | `DeviceLocationResource.getLocation` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `DeviceLogPluginSettingsResource.getSettings` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `DeviceLogPluginSettingsResource.saveMainSettings` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule` | `DeviceLogPluginSettingsResource.saveSettingsRule` | `LegacyAndroidCommands.SaveLogRule`, nginx → Java |
| DELETE | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule/{id}` | `DeviceLogPluginSettingsResource.removeRule` | `LegacyAndroidCommands.DeleteLogRule`, nginx → Java |
| POST | `/rest/plugins/devicelog/log/list/{deviceNumber}` | `DeviceLogResource.uploadLogs` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/devicelog/log/private/search` | `DeviceLogResource.getLogs` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/devicelog/log/private/search/export` | `DeviceLogResource.exportLogs` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/devicelog/log/rules/{deviceNumber}` | `DeviceLogResource.getDeviceLogRules` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/deviceremote/private/settings` | `DeviceRemoteResource.getSettings` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceremote/private/settings` | `DeviceRemoteResource.saveSettings` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceremote/private/start` | `DeviceRemoteResource.startSession` | `LegacyAndroidCommands.Remote`, nginx → Java |
| GET | `/rest/plugins/deviceremote/private/status/{deviceId}` | `DeviceRemoteResource.getStatus` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceremote/private/stop` | `DeviceRemoteResource.stopSession` | `LegacyAndroidCommands.Remote`, nginx → Java |
| POST | `/rest/plugins/deviceremote/public/launch/{number}` | `DeviceRemoteResource.confirmLaunch` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/deviceremote/public/session/{number}` | `DeviceRemoteResource.getSessionForDevice` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/deviceremote/public/status/{number}` | `DeviceRemoteResource.reportStatus` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/deviceremote/public/stop/{number}` | `DeviceRemoteResource.confirmStop` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/lock` | `DeviceResetResource.requestLock` | `LegacyAndroidCommands.Reset`, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/password` | `DeviceResetResource.requestPasswordReset` | `LegacyAndroidCommands.Reset`, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/reboot` | `DeviceResetResource.requestReboot` | `LegacyAndroidCommands.Reset`, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/reset` | `DeviceResetResource.requestReset` | `LegacyAndroidCommands.Reset`, nginx → Java |
| GET | `/rest/plugins/devicereset/private/status/{deviceId}` | `DeviceResetResource.getStatus` | Go за флагом, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/unlock` | `DeviceResetResource.requestUnlock` | `LegacyAndroidCommands.Reset`, nginx → Java |
| POST | `/rest/plugins/devicereset/public/{number}` | `DeviceResetResource.confirmReset` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/devicereset/public/password/{number}` | `DeviceResetResource.confirmPasswordReset` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/devicereset/public/reboot/{number}` | `DeviceResetResource.confirmReboot` | Go за флагом, nginx → Java |
| PUT | `/rest/private/devices` | `DeviceResource.updateDevice` | `LegacyAndroidCommands.SaveDevice`, nginx → Java |
| DELETE | `/rest/private/devices/{id}` | `DeviceResource.removeDevice` | `LegacyRemoveDevices`, nginx → Java |
| GET | `/rest/private/devices/{id}/applicationSettings` | `DeviceResource.getDeviceApplicationSettings` | Go за флагом, nginx → Java |
| POST | `/rest/private/devices/{id}/applicationSettings` | `DeviceResource.saveDeviceApplicationSettings` | Go за флагом, nginx → Java |
| POST | `/rest/private/devices/{id}/applicationSettings/notify` | `DeviceResource.notifyDevicesOnUpdate` | `LegacyAndroidCommands.NotifyApplicationSettings`, nginx → Java |
| POST | `/rest/private/devices/{id}/description` | `DeviceResource.saveDeviceDescription` | Go за флагом, nginx → Java |
| POST | `/rest/private/devices/autocomplete` | `DeviceResource.getDevicesForAutocomplete` | Go за флагом, nginx → Java |
| POST | `/rest/private/devices/deleteBulk` | `DeviceResource.removeBulkDevices` | `LegacyRemoveDevices`, nginx → Java |
| POST | `/rest/private/devices/groupBulk` | `DeviceResource.updateDeviceGroupBulk` | `LegacyDeviceGroupBulk`, nginx → Java |
| GET | `/rest/private/devices/number/{number}` | `DeviceResource.getDevice` | `LegacyDeviceByNumber`, nginx → Java |
| POST | `/rest/private/devices/search` | `DeviceResource.getAllDevices` | `LegacySearchDevices`, nginx → Java |
| POST | `/rest/private/web-ui-files` | `FilesResource.uploadFiles` | `LegacyFileWrites.UploadApplication`, nginx → Java |
| GET | `/rest/private/web-ui-files/{filePath}` | `FilesResource.downloadFile` | `LegacyFileWrites.Download`, nginx → Java |
| GET | `/rest/private/web-ui-files/apps/{url}` | `FilesResource.getApplicationsForFile` | Go за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files/configurations` | `FilesResource.updateFileConfigurations` | `LegacyAndroidCommands.SaveFileConfigurations`, nginx → Java |
| GET | `/rest/private/web-ui-files/configurations/{id}` | `FilesResource.getFileConfigurations` | Go за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/limit` | `FilesResource.getStorageLimit` | Go за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files/raw` | `FilesResource.uploadFilesRaw` | `LegacyFileWrites.UploadRaw`, nginx → Java |
| POST | `/rest/private/web-ui-files/remove` | `FilesResource.removeFile` | `LegacyFileWrites.Remove`, nginx → Java |
| GET | `/rest/private/web-ui-files/search` | `FilesResource.getAllFiles` | Go за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/search/{value}` | `FilesResource.getFilesByName` | Go за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files/update` | `FilesResource.updateFile` | `LegacyFileWrites.Update`, nginx → Java |
| PUT | `/rest/private/groups` | `GroupResource.updateGroup` | Go за флагом, nginx → Java |
| DELETE | `/rest/private/groups/{id}` | `GroupResource.removeGroup` | Go за флагом, nginx → Java |
| POST | `/rest/private/groups/autocomplete` | `GroupResource.getGroupsForAutocomplete` | Go за флагом, nginx → Java |
| GET | `/rest/private/groups/search` | `GroupResource.getAllGroups` | Go за флагом, nginx → Java |
| GET | `/rest/private/groups/search/{value}` | `GroupResource.searchGroups` | Go за флагом, nginx → Java |
| POST | `/rest/private/hints/disable` | `HintResource.disableHints` | Go за флагом, nginx → Java |
| POST | `/rest/private/hints/enable` | `HintResource.enableHints` | Go за флагом, nginx → Java |
| GET | `/rest/private/hints/history` | `HintResource.getShownHints` | Go за флагом, nginx → Java |
| POST | `/rest/private/hints/history` | `HintResource.markHintAsShown` | Go за флагом, nginx → Java |
| POST | `/rest/private/icon-files` | `IconFileResource.uploadIconFile` | `LegacyFileWrites.DirectUpload`, nginx → Java |
| PUT | `/rest/private/icons` | `IconResource.createIcon` | Go за флагом, nginx → Java |
| DELETE | `/rest/private/icons/{id}` | `IconResource.removeIcon` | Go за флагом, nginx → Java |
| GET | `/rest/private/icons/search` | `IconResource.getIcons` | Go за флагом, nginx → Java |
| GET | `/rest/private/icons/search/{value}` | `IconResource.searchIcons` | Go за флагом, nginx → Java |
| POST | `/rest/public/jwt/login` | `JWTAuthResource.login` | За флагом, nginx → Java |
| DELETE | `/rest/plugins/messaging/{id}` | `MessagingResource.removeDevice` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/messaging/private/purge/{days}` | `MessagingResource.purgeMessages` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/messaging/private/search` | `MessagingResource.getMessages` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/messaging/private/send` | `MessagingResource.sendMessage` | `LegacyAndroidCommands.Send`, nginx → Java |
| GET | `/rest/plugins/messaging/public/status/{id}/{status}` | `MessagingResource.setMessageStatus` | `LegacyMessageReceipt`, nginx → Java |
| GET | `/rest/notifications/device/{deviceNumber}` | `NotificationResource.getPushMessages` | Go за флагом опроса, nginx → Java |
| GET | `/rest/public/passwordReset/canRecover` | `PasswordResetResource.canRecover` | `LegacyAccountRecovery.CanRecover`, nginx → Java |
| GET | `/rest/public/passwordReset/recover/{username}` | `PasswordResetResource.recover` | `LegacyAccountRecovery.Recover`, nginx → Java |
| POST | `/rest/public/passwordReset/reset` | `PasswordResetResource.updatePassword` | `LegacyAccountRecovery.ResetPassword`, nginx → Java |
| GET | `/rest/public/passwordReset/settings/{token}` | `PasswordResetResource.getSettings` | `LegacyAccountRecovery.ResetSettings`, nginx → Java |
| GET | `/rest/plugin/main/private/active` | `PluginResource.getActivePlugins` | Go за флагом, nginx → Java |
| GET | `/rest/plugin/main/private/available` | `PluginResource.getAvailablePlugins` | Go за флагом, nginx → Java |
| POST | `/rest/plugin/main/private/disabled` | `PluginResource.saveUsedPlugins` | Go за флагом, nginx → Java |
| GET | `/rest/plugin/main/public/registered` | `PluginResource.getRegisteredPlugins` | Go за флагом, nginx → Java |
| GET | `/rest/public/files/{filePath}` | `PublicFilesResource.downloadFile` | Выведен из Go API, `410 Gone`, nginx → Java |
| POST | `/rest/public/applications/upload` | `PublicResource.uploadFiles` | `LegacyFileWrites.DeviceApplicationUpload`, nginx → Java |
| GET | `/rest/public/logo` | `PublicResource.getRebrandedLogo` | Go за флагом, nginx → Java |
| GET | `/rest/public/name` | `PublicResource.getRebranding` | Go за флагом, nginx → Java |
| POST | `/rest/private/push` | `PushApiResource.sendPush` | `LegacyAndroidCommands.Send`, nginx → Java |
| DELETE | `/rest/plugins/push/private/{id}` | `PushResource.removeMessage` | Go за флагом, nginx → Java |
| GET | `/rest/plugins/push/private/purge/{days}` | `PushResource.purgeMessages` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/push/private/search` | `PushResource.getMessages` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/push/private/searchTasks` | `PushResource.getTasks` | Go за флагом, nginx → Java |
| POST | `/rest/plugins/push/private/send` | `PushResource.sendMessage` | `LegacyAndroidCommands.Send`, nginx → Java |
| PUT | `/rest/plugins/push/private/task` | `PushResource.saveTask` | Go за флагом, nginx → Java |
| DELETE | `/rest/plugins/push/private/task/{id}` | `PushResource.removeTask` | Go за флагом, nginx → Java |
| GET | `/rest/public/qr/{id}` | `QRCodeResource.generateQRCode` | `LegacyProvisioning.QR`, nginx → Java |
| GET | `/rest/public/qr/json/{id}` | `QRCodeResource.generateJSON` | `LegacyProvisioning.QR`, nginx → Java |
| GET | `/rest/private/settings` | `SettingsResource.getSettings` | Go за флагом, nginx → Java |
| POST | `/rest/private/settings/design` | `SettingsResource.updateDefaultDesignSettings` | Go за флагом, nginx → Java |
| POST | `/rest/private/settings/lang` | `SettingsResource.updateLanguageSettings` | Go за флагом, nginx → Java |
| POST | `/rest/private/settings/misc` | `SettingsResource.updateMiscSettings` | Go за флагом, nginx → Java |
| GET | `/rest/private/settings/userRole/{roleId}` | `SettingsResource.getUserRoleSettings` | Go за флагом, nginx → Java |
| POST | `/rest/private/settings/userRoles/common` | `SettingsResource.updateUserRoleCommonSettings` | Go за флагом, nginx → Java |
| GET | `/rest/public/signup/canSignup` | `SignupResource.canSignup` | `LegacyAccountRecovery.CanSignup`, nginx → Java |
| POST | `/rest/public/signup/complete` | `SignupResource.complete` | `LegacyAccountRecovery.Complete`, nginx → Java |
| POST | `/rest/public/signup/verifyEmail` | `SignupResource.verifyEmail` | `LegacyAccountRecovery.VerifyEmail`, nginx → Java |
| GET | `/rest/public/signup/verifyToken/{token}` | `SignupResource.verifyToken` | `LegacyAccountRecovery.VerifyToken`, nginx → Java |
| PUT | `/rest/public/stats` | `StatsResource.saveStats` | `LegacySaveUsageStats`, nginx → Java |
| GET | `/rest/private/summary/devices` | `SummaryResource.getDeviceStats` | `LegacyDeviceSummary`, nginx → Java |
| POST | `/rest/public/sync/applicationSettings/{deviceId}` | `SyncResource.saveApplicationSettings` | Go за флагом, nginx → Java |
| GET | `/rest/public/sync/configuration/{deviceId}` | `SyncResource.getDeviceSetting` | Go за флагом конфигурации, nginx → Java |
| POST | `/rest/public/sync/configuration/{deviceId}` | `SyncResource.enrollDevice` | Go за флагом конфигурации, nginx → Java |
| POST | `/rest/public/sync/info` | `SyncResource.updateDeviceInfo` | Go за флагом, nginx → Java |
| POST | `/rest/private/update` | `UpdateResource.downloadUpdates` | `LegacyUpdates.Apply`, nginx → Java |
| GET | `/rest/private/update/check` | `UpdateResource.checkUpdates` | `LegacyUpdates.Check`, nginx → Java |
| PUT | `/rest/private/users` | `UserResource.updateUser` | `LegacySaveUser`, nginx → Java |
| GET | `/rest/private/users/{id}` | `UserResource.getUserDetails` | Go за флагом, nginx → Java |
| GET | `/rest/private/users/all` | `UserResource.getUsers` | Go за флагом, nginx → Java |
| GET | `/rest/private/users/current` | `UserResource.getCurrentUserDetails` | JWT за флагом, nginx → Java |
| PUT | `/rest/private/users/current` | `UserResource.updatePassword` | JWT за флагом, nginx → Java |
| PUT | `/rest/private/users/details` | `UserResource.updateUserDetails` | `LegacySaveUserDetails`, nginx → Java |
| GET | `/rest/private/users/impersonate/{id}` | `UserResource.login` | `LegacySessions.Impersonate`, nginx → Java |
| DELETE | `/rest/private/users/other/{id}` | `UserResource.deleteUser` | `LegacyDeleteUser`, nginx → Java |
| GET | `/rest/private/users/roles` | `UserResource.listUserRoles` | Go за флагом, nginx → Java |
| GET | `/rest/private/users/superadmin/all/{customerId}` | `UserResource.getCustomerUsersBySuperAdmin` | Go за флагом, nginx → Java |
| PUT | `/rest/private/users/superadmin/password` | `UserResource.updatePasswordBySuperAdmin` | `LegacySuperAdminPassword`, nginx → Java |
| PUT | `/rest/private/roles` | `UserRoleResource.updateRole` | `LegacySaveRole`, nginx → Java |
| DELETE | `/rest/private/roles/{id}` | `UserRoleResource.removeUserRole` | `LegacyDeleteRole`, nginx → Java |
| GET | `/rest/private/roles/all` | `UserRoleResource.getAllRoles` | Go за флагом, nginx → Java |
| GET | `/rest/private/roles/permissions` | `UserRoleResource.getPermissions` | Go за флагом, nginx → Java |
| POST | `/rest/videos` | `VideosResource.uploadVideo` | `LegacyVideos.Upload`, nginx → Java |
| GET | `/rest/videos/{fileName}` | `VideosResource.downloadVideo` | `LegacyVideos.Download`, nginx → Java |

## Маршруты Go

Источники [main.go](../server-windows/main.go), [legacy_console_admin_routes.go](../server-windows/legacy_console_admin_routes.go), [legacy_transition_routes.go](../server-windows/legacy_transition_routes.go) и [legacy_final_routes.go](../server-windows/legacy_final_routes.go). В перечне 332 пары «метод + путь», включая явно зарегистрированные `HEAD` для статических приложений и файлов Android и ответ `410 Gone`. Штатный nginx направляет их в Go, кроме явно отмеченных маршрутов.

| Метод | Путь | Обработчик Go | Группа |
| --- | --- | --- | --- |
| GET | `/storage/apps/*filepath` | `gin.Dir` | Статические приложения |
| HEAD | `/storage/apps/*filepath` | `gin.Dir` | Статические приложения |
| POST | `/rest/public/jwt/login` | `ConsolePasswordLogin` | Вход за флагом, nginx → Java |
| GET | `/rest/private/users/current` | `LegacyCurrentUser` | JWT за флагом, nginx → Java |
| PUT | `/rest/private/users/current` | [LegacyChangePassword](../server-windows/internal/handlers/legacy_password_change.go) | JWT за флагом, nginx → Java |
| POST | `/rest/public/sync/applicationSettings/{deviceId}` | [AndroidSyncApplicationSettings](../server-windows/internal/handlers/android_sync_settings.go) | Android sync за флагом, nginx → Java |
| POST | `/rest/public/sync/info` | [AndroidSyncInfo](../server-windows/internal/handlers/android_sync_info.go) | Android sync за флагом, nginx → Java |
| GET | `/rest/public/sync/configuration/{deviceId}` | [AndroidSyncConfiguration](../server-windows/internal/handlers/android_sync_configuration.go) | Конфигурация за флагом, nginx → Java |
| POST | `/rest/public/sync/configuration/{deviceId}` | [AndroidSyncConfiguration](../server-windows/internal/handlers/android_sync_configuration.go) | Регистрация за флагом, nginx → Java |
| GET | `/rest/notifications/device/{deviceNumber}` | [AndroidNotifications](../server-windows/internal/handlers/android_notifications.go) | Периодический опрос за флагом, nginx → Java |
| GET | `/rest/notification/polling/{number}` | [AndroidLongPoll](../server-windows/internal/handlers/android_long_poll.go) | Long polling за флагом, nginx → Java |
| GET | `/files/*` | [AndroidLegacyDownload](../server-windows/internal/handlers/android_legacy_files.go) | Android-файлы за флагом, nginx → Java |
| HEAD | `/files/*` | [AndroidLegacyDownload](../server-windows/internal/handlers/android_legacy_files.go) | Android-файлы за флагом, nginx → Java |
| POST | `/rest/plugins/devicereset/public/{number}` | [AndroidFactoryResetAcknowledged](../server-windows/internal/handlers/android_legacy_plugins.go) | Android ACK за флагом, nginx → Java |
| POST | `/rest/plugins/devicereset/public/reboot/{number}` | [AndroidRebootAcknowledged](../server-windows/internal/handlers/android_legacy_plugins.go) | Android ACK за флагом, nginx → Java |
| POST | `/rest/plugins/devicereset/public/password/{number}` | [AndroidPasswordResetAcknowledged](../server-windows/internal/handlers/android_legacy_plugins.go) | Android ACK за флагом, nginx → Java |
| GET | `/rest/plugins/devicelog/log/rules/{deviceNumber}` | [AndroidLegacyLogRules](../server-windows/internal/handlers/android_legacy_log.go) | Android-плагины за флагом, nginx → Java |
| POST | `/rest/plugins/devicelog/log/list/{deviceNumber}` | [AndroidLegacyUploadLogs](../server-windows/internal/handlers/android_legacy_log.go) | Android-плагины за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/device/{deviceNumber}` | [AndroidLegacyDeviceInfoSettings](../server-windows/internal/handlers/android_legacy_deviceinfo.go) | Android-плагины за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceinfo/deviceinfo/public/{deviceNumber}` | [AndroidLegacyUploadDeviceInfo](../server-windows/internal/handlers/android_legacy_deviceinfo.go) | Android-плагины за флагом, nginx → Java |
| GET | `/rest/public/name` | [LegacyPublicName](../server-windows/internal/handlers/legacy_public.go) | Ребрендинг за флагом, nginx → Java |
| POST | `/rest/plugins/deviceremote/public/launch/{number}` | [AndroidLegacyRemoteLaunch](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote за флагом, nginx → Java |
| POST | `/rest/plugins/deviceremote/public/stop/{number}` | [AndroidLegacyRemoteStop](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote за флагом, nginx → Java |
| GET | `/rest/plugins/deviceremote/public/session/{number}` | [AndroidLegacyRemoteSession](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote за флагом, nginx → Java |
| POST | `/rest/plugins/deviceremote/public/status/{number}` | [AndroidLegacyRemoteReport](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote за флагом, nginx → Java |
| GET | `/rest/plugins/deviceremote/private/settings` | [LegacyAndroidRemoteSettings](../server-windows/internal/handlers/legacy_android_console.go) | JWT консоли за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceremote/private/settings` | [LegacyAndroidSaveRemoteSettings](../server-windows/internal/handlers/legacy_android_console.go) | JWT консоли за флагом, nginx → Java |
| GET | `/rest/plugins/deviceremote/private/status/{deviceId}` | [LegacyAndroidRemoteStatus](../server-windows/internal/handlers/legacy_android_console.go) | JWT консоли за флагом, nginx → Java |
| GET | `/rest/plugins/devicereset/private/status/{deviceId}` | [LegacyAndroidResetStatus](../server-windows/internal/handlers/legacy_android_console.go) | JWT консоли за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | [LegacyAndroidConsoleDeviceInfoSettings](../server-windows/internal/handlers/legacy_android_console.go) | JWT консоли за флагом, nginx → Java |
| GET | `/rest/public/logo` | [LegacyPublicLogo](../server-windows/internal/handlers/legacy_public.go) | Ребрендинг за флагом, nginx → Java |
| GET | `/rest/private/configurations/search` | [LegacyConfigurationSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| GET | `/rest/private/configurations/search/{value}` | [LegacyConfigurationSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| GET | `/rest/private/configurations/list` | [LegacyConfigurationNames](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| POST | `/rest/private/configurations/autocomplete` | [LegacyConfigurationNames](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| GET | `/rest/private/groups/search` | [LegacyGroupSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| GET | `/rest/private/groups/search/{value}` | [LegacyGroupSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| POST | `/rest/private/groups/autocomplete` | [LegacyGroupAutocomplete](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| GET | `/rest/private/icons/search` | [LegacyIconSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| GET | `/rest/private/icons/search/{value}` | [LegacyIconSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| POST | `/rest/private/devices/autocomplete` | [LegacyDeviceAutocomplete](../server-windows/internal/handlers/legacy_console_lookups.go) | Поиск в консоли за флагом, nginx → Java |
| GET | `/rest/private/applications/{id}` | [LegacyApplicationDetails](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/applications/{id}/versions` | [LegacyApplicationVersions](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/applications/admin/search` | [LegacyAdminApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/applications/admin/search/{value}` | [LegacyAdminApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| POST | `/rest/private/applications/autocomplete` | [LegacyApplicationAutocomplete](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/applications/configurations/{id}` | [LegacyApplicationConfigurations](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/applications/search` | [LegacyApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/applications/search/{value}` | [LegacyApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/applications/version/{id}/configurations` | [LegacyApplicationVersionConfigurations](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/configurations/applications` | [LegacyApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/configurations/applications/{id}` | [LegacyConfigurationApplications](../server-windows/internal/handlers/legacy_console_catalog.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/customers/prefix/{prefix}/used` | [LegacyCustomerPrefixUsed](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| POST | `/rest/private/hints/disable` | [LegacyDisableHints](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| POST | `/rest/private/hints/enable` | [LegacyEnableHints](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/hints/history` | [LegacyHintHistory](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| POST | `/rest/private/hints/history` | [LegacyMarkHintShown](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/settings/userRole/{roleId}` | [LegacyRoleSettings](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/users/roles` | [LegacyAssignableRoles](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/roles/all` | [LegacyManagedRoles](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/rest/private/roles/permissions` | [LegacyRolePermissions](../server-windows/internal/handlers/legacy_console_preferences.go) | Каталог и настройки за флагом, nginx → Java |
| GET | `/storage/files/*filepath` | `ServeStoredFile` | Публичный |
| GET | `/api/windows/enroll` | `GetEnrollBootstrapScript` | Публичный |
| GET | `/rest/windows/enroll` | `GetEnrollBootstrapScript` | Публичный |
| GET | `/api/public/device-info/:deviceId` | `GetPublicDeviceInfo` | Публичный |
| GET | `/api/auth/sso-status` | `GetPublicSSOStatus` | Публичный |
| GET | `/rest/auth/sso-status` | `GetPublicSSOStatus` | Публичный |
| GET | `/api/auth/login/microsoft` | `StartMicrosoftOAuth` | Публичный |
| GET | `/rest/auth/login/microsoft` | `StartMicrosoftOAuth` | Публичный |
| GET | `/api/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Публичный |
| GET | `/rest/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Публичный |
| GET | `/api/windows/public/sso-status` | `GetPublicSSOStatus` | Публичный |
| GET | `/api/windows/public/auth/login/microsoft` | `StartMicrosoftOAuth` | Публичный |
| GET | `/api/windows/public/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Публичный |
| POST | `/api/windows/register` | `RegisterBootstrap` | Публичный |
| GET | `/storage/singularity-autopilot/singularity-agent.exe` | `DownloadAgentBinary` | Публичный бинарник Windows-агента |
| GET | `/api/terminal/client` | `HandleAgentTerminal` | WebSocket Windows-агента |
| GET | `/api/terminal/agent` | `HandleAgentTerminal` | WebSocket Windows-агента |
| GET | `/api/taskmgr/agent` | `HandleAgentTaskManager` | WebSocket Windows-агента |
| GET | `/api/filexplorer/agent` | `HandleAgentFileExplorer` | WebSocket Windows-агента |
| GET | `/api/terminal/operator` | `HandleAdminTerminal` | WebSocket оператора |
| GET | `/api/terminal/admin` | `HandleAdminTerminal` | WebSocket оператора |
| GET | `/api/taskmgr/admin` | `HandleAdminTaskManager` | WebSocket оператора |
| GET | `/api/filexplorer/admin` | `HandleAdminFileExplorer` | WebSocket оператора |
| GET | `/rest/windows/health` | Проверка здоровья | Публичный Windows |
| GET | `/rest/windows/downloads/:downloadToken` | `DownloadInstaller` | Публичный Windows |
| GET | `/rest/windows/public/sso-status` | `GetPublicSSOStatus` | Публичный Windows |
| GET | `/rest/windows/public/auth/login/microsoft` | `StartMicrosoftOAuth` | Публичный Windows |
| GET | `/rest/windows/public/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Публичный Windows |
| POST | `/rest/windows/enroll` | `Enroll` | Enrollment и обновление токена |
| POST | `/rest/windows/token/refresh` | `RefreshAgentToken` | Enrollment и обновление токена |
| POST | `/rest/windows/checkin` | `Checkin` | Windows-агент |
| POST | `/rest/windows/inventory` | `Inventory` | Windows-агент |
| POST | `/rest/windows/uninstall` | `Uninstall` | Windows-агент |
| GET | `/rest/windows/commands/poll` | `PollCommand` | Windows-агент |
| POST | `/rest/windows/commands/:commandId/complete` | `CompleteCommand` | Windows-агент |
| POST | `/rest/windows/commands/:commandId/result` | `SubmitCommandResult` | Windows-агент |
| GET | `/rest/windows/devices/:hardwareId/configurations` | `GetDeviceConfigurations` | Windows-агент |
| POST | `/rest/windows/devices/:hardwareId/policy-enforcement` | `ReportPolicyEnforcement` | Windows-агент |
| POST | `/rest/windows/devices/:hardwareId/bitlocker-key` | `SubmitBitLockerKey` | Windows-агент |
| POST | `/rest/windows/devices/:hardwareId/provisioning-complete` | `ReportProvisioningComplete` | Windows-агент |
| POST | `/rest/windows/devices/:hardwareId/apps/status` | `ReportDeviceAppStatus` | Windows-агент |
| POST | `/rest/windows/devices/:hardwareId/logs/app-install` | `ReportAppInstallLog` | Windows-агент |
| POST | `/rest/windows/devices/:hardwareId/logs/file-deployment` | `ReportFileDeploymentLog` | Windows-агент |
| GET | `/rest/windows/devices/:hardwareId/effective-config` | `GetDeviceEffectiveConfig` | Windows-агент или консоль |
| GET | `/rest/windows/dashboard/summary` | `GetDashboardSummary` | Консоль Windows |
| GET | `/rest/windows/dashboard/attention-devices` | `GetDashboardAttentionDevices` | Консоль Windows |
| GET | `/rest/windows/dashboard/app-version-mismatches` | `GetDashboardAppVersionMismatches` | Консоль Windows |
| GET | `/rest/windows/devices` | `ListDevices` | Консоль Windows |
| GET | `/rest/windows/devices/:hardwareId` | `GetDevice` | Консоль Windows |
| PATCH | `/rest/windows/devices/:hardwareId/group` | `UpdateDeviceGroupMembership` | Консоль Windows |
| DELETE | `/rest/windows/devices/:hardwareId` | `DeleteDevice` | Консоль Windows |
| POST | `/rest/windows/devices/:hardwareId/commands` | `EnqueueCommand` | Консоль Windows |
| GET | `/rest/windows/devices/:hardwareId/commands/latest` | `GetLatestCommand` | Консоль Windows |
| GET | `/rest/windows/devices/:hardwareId/logs` | `ListDeviceCommandLogs` | Консоль Windows |
| GET | `/rest/windows/devices/:hardwareId/terminal` | `HandleAdminTerminal` | Консоль Windows |
| GET | `/rest/windows/devices/:hardwareId/services` | `GetDeviceServices` | Консоль Windows |
| POST | `/rest/windows/devices/:hardwareId/services/refresh` | `RefreshDeviceServices` | Консоль Windows |
| POST | `/rest/windows/devices/:hardwareId/services/:serviceName/restart` | `RestartDeviceService` | Консоль Windows |
| GET | `/rest/windows/enrollment-setup` | `GetEnrollmentSetup` | Консоль Windows |
| GET | `/rest/windows/enrollment-provisioning` | `GetEnrollmentProvisioning` | Консоль Windows |
| PUT | `/rest/windows/enrollment-provisioning` | `UpdateEnrollmentProvisioning` | Консоль Windows |
| GET | `/rest/windows/enrollment-security` | `GetEnrollmentSecurity` | Консоль Windows |
| PUT | `/rest/windows/enrollment-security` | `UpdateEnrollmentSecurity` | Консоль Windows |
| GET | `/rest/windows/autopilot-agent` | `GetAutopilotAgent` | Консоль Windows |
| POST | `/rest/windows/autopilot-agent/upload` | `UploadAutopilotAgent` | Консоль Windows |
| POST | `/rest/windows/enrollment-token` | `CreateEnrollmentToken` | Консоль Windows |
| GET | `/rest/windows/installers/default` | `GetDefaultInstaller` | Консоль Windows |
| POST | `/rest/windows/installers/default` | `RegisterDefaultInstaller` | Консоль Windows |
| POST | `/rest/windows/installers/link` | `LinkInstaller` | Консоль Windows |
| GET | `/rest/windows/configurations` | `ListConfigProfiles` | Консоль Windows |
| POST | `/rest/windows/configurations` | `CreateConfigProfile` | Консоль Windows |
| GET | `/rest/windows/configurations/:id` | `GetConfigProfile` | Консоль Windows |
| PUT | `/rest/windows/configurations/:id` | `UpdateConfigProfile` | Консоль Windows |
| DELETE | `/rest/windows/configurations/:id` | `DeleteConfigProfile` | Консоль Windows |
| GET | `/rest/windows/configurations/:id/assignments` | `GetConfigProfileAssignments` | Консоль Windows |
| POST | `/rest/windows/configurations/:id/assign` | `AssignConfigProfile` | Консоль Windows |
| GET | `/rest/windows/configurations/:id/apps` | `GetConfigProfileApps` | Консоль Windows |
| POST | `/rest/windows/configurations/:id/apps` | `AssignConfigProfileApps` | Консоль Windows |
| GET | `/rest/windows/configurations/:id/policies` | `GetConfigProfilePolicies` | Консоль Windows |
| PUT | `/rest/windows/configurations/:id/policies` | `ReplaceConfigProfilePolicies` | Консоль Windows |
| GET | `/rest/windows/configurations/:id/file-deployments` | `GetConfigProfileFileDeployments` | Консоль Windows |
| POST | `/rest/windows/configurations/:id/file-deployments` | `AssignConfigProfileFileDeployments` | Консоль Windows |
| GET | `/rest/windows/files` | `ListStoredFiles` | Консоль Windows |
| POST | `/rest/windows/files/upload` | `UploadStoredFile` | Консоль Windows |
| DELETE | `/rest/windows/files/:id` | `DeleteStoredFile` | Консоль Windows |
| GET | `/rest/windows/scripts` | `ListPowerShellScripts` | Консоль Windows |
| POST | `/rest/windows/scripts` | `CreatePowerShellScript` | Консоль Windows |
| GET | `/rest/windows/scripts/:id` | `GetPowerShellScript` | Консоль Windows |
| PUT | `/rest/windows/scripts/:id` | `UpdatePowerShellScript` | Консоль Windows |
| DELETE | `/rest/windows/scripts/:id` | `DeletePowerShellScript` | Консоль Windows |
| GET | `/rest/windows/apps` | `ListSoftwareApps` | Консоль Windows |
| POST | `/rest/windows/applications/upload` | `UploadApplication` | Консоль Windows |
| POST | `/rest/windows/apps` | `CreateSoftwareApp` | Консоль Windows |
| GET | `/rest/windows/apps/:id` | `GetSoftwareApp` | Консоль Windows |
| PUT | `/rest/windows/apps/:id` | `UpdateSoftwareApp` | Консоль Windows |
| POST | `/rest/windows/apps/:id/versions` | `CreateApplicationVersion` | Консоль Windows |
| PUT | `/rest/windows/apps/:id/versions/:versionId` | `UpdateApplicationVersion` | Консоль Windows |
| DELETE | `/rest/windows/apps/:id/versions/:versionId` | `DeleteApplicationVersion` | Консоль Windows |
| DELETE | `/rest/windows/apps/:id` | `DeleteSoftwareApp` | Консоль Windows |
| GET | `/rest/windows/devices/:hardwareId/apps/status` | `GetDeviceAppStatuses` | Консоль Windows |
| POST | `/rest/windows/devices/:hardwareId/apps/:appId/assign` | `AssignDeviceApp` | Консоль Windows |
| DELETE | `/rest/windows/devices/:hardwareId/apps/:appId/assign` | `UnassignDeviceApp` | Консоль Windows |
| POST | `/rest/windows/devices/:hardwareId/apps/:appId/retry` | `RetryDeviceApp` | Консоль Windows |
| GET | `/rest/windows/groups` | `ListDeviceGroups` | Консоль Windows |
| GET | `/rest/windows/groups/:id` | `GetDeviceGroup` | Консоль Windows |
| POST | `/rest/windows/groups` | `CreateDeviceGroup` | Консоль Windows |
| PUT | `/rest/windows/groups/:id` | `UpdateDeviceGroup` | Консоль Windows |
| DELETE | `/rest/windows/groups/:id` | `DeleteDeviceGroup` | Консоль Windows |
| GET | `/rest/windows/roles` | `ListRoleMatrix` | Консоль Windows |
| PUT | `/rest/windows/roles/:roleId` | `UpdateRoleMatrix` | Консоль Windows |
| GET | `/rest/windows/console/roles` | `ListConsoleRoles` | Консоль Windows |
| GET | `/rest/windows/console/role-permissions` | `ListConsoleRolePermissions` | Консоль Windows |
| GET | `/rest/windows/console/users` | `ListConsoleUsers` | Консоль Windows |
| GET | `/rest/windows/console/user-roles` | `ListConsoleUserRoles` | Консоль Windows |
| PUT | `/rest/windows/console/users` | `UpsertConsoleUser` | Консоль Windows |
| DELETE | `/rest/windows/console/users/:userId` | `DeleteConsoleUser` | Консоль Windows |
| GET | `/rest/windows/console/settings` | `GetConsoleSettings` | Консоль Windows |
| POST | `/rest/windows/android/devices/search` | `SearchAndroidDevices` | Консоль Windows |
| GET | `/rest/windows/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Консоль Windows |
| GET | `/rest/windows/me` | `GetConsoleProfile` | Консоль Windows |
| GET | `/rest/windows/sso-settings` | `GetSSOSettings` | Консоль Windows |
| PUT | `/rest/windows/sso-settings` | `UpdateSSOSettings` | Консоль Windows |
| GET | `/rest/sso/settings` | `GetSSOSettings` | Консоль SSO |
| PUT | `/rest/sso/settings` | `UpdateSSOSettings` | Консоль SSO |
| GET | `/api/sso/settings` | `GetSSOSettings` | Консоль SSO |
| PUT | `/api/sso/settings` | `UpdateSSOSettings` | Консоль SSO |
| GET | `/api/windows/roles` | `ListRoleMatrix` | Консоль Windows |
| PUT | `/api/windows/roles/:roleId` | `UpdateRoleMatrix` | Консоль Windows |
| GET | `/api/windows/console/roles` | `ListConsoleRoles` | Консоль Windows |
| GET | `/api/windows/console/role-permissions` | `ListConsoleRolePermissions` | Консоль Windows |
| GET | `/api/windows/console/users` | `ListConsoleUsers` | Консоль Windows |
| GET | `/api/windows/console/user-roles` | `ListConsoleUserRoles` | Консоль Windows |
| PUT | `/api/windows/console/users` | `UpsertConsoleUser` | Консоль Windows |
| DELETE | `/api/windows/console/users/:userId` | `DeleteConsoleUser` | Консоль Windows |
| GET | `/api/windows/console/settings` | `GetConsoleSettings` | Консоль Windows |
| POST | `/api/windows/android/devices/search` | `SearchAndroidDevices` | Консоль Windows |
| GET | `/api/windows/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Консоль Windows |
| GET | `/api/windows/me` | `GetConsoleProfile` | Консоль Windows |
| GET | `/api/windows/sso-settings` | `GetSSOSettings` | Консоль Windows |
| PUT | `/api/windows/sso-settings` | `UpdateSSOSettings` | Консоль Windows |
| POST | `/rest/android/devices/search` | `SearchAndroidDevices` | Консоль Android |
| GET | `/rest/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Консоль Android |
| POST | `/api/android/devices/search` | `SearchAndroidDevices` | Консоль Android |
| GET | `/api/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Консоль Android |
| PUT | `/rest/private/applications/validatePkg` | `LegacyValidateApplication` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/audit/private/log/search` | `LegacyAuditSearch` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/customers/{id}/edit` | `LegacyCustomerDetails` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/customers/search` | `LegacyCustomerSearch` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/private/customers/search` | `LegacyCustomerSearch` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/customers/search/{value}` | `LegacyCustomerSearch` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/{deviceNumber}` | `LegacyDeviceInfoDetails` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/export` | `LegacyDeviceInfoHistory` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/search/device` | `LegacyDeviceInfoLookup` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/search/dynamic` | `LegacyDeviceInfoHistory` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinventory/private/{deviceNumber}` | `LegacyDeviceInventory` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/deviceinventory/public/upload` | `LegacyUploadDeviceInventory` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugins/devicelocation/private/{deviceNumber}` | `LegacyDeviceLocation` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `LegacyDeviceLogSettings` | Консоль и плагины за флагом, nginx → Java |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `LegacySaveDeviceLogSettings` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/devicelog/log/private/search` | `LegacyDeviceLogSearch` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/devicelog/log/private/search/export` | `LegacyDeviceLogSearch` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/devices/{id}/applicationSettings` | `LegacyDeviceApplicationSettings` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/private/devices/{id}/applicationSettings` | `LegacySaveDeviceApplicationSettings` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/private/devices/{id}/description` | `LegacySaveDeviceDescription` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/apps/{url}` | `LegacyFileApplications` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/configurations/{id}` | `LegacyFileConfigurations` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/limit` | `LegacyConsoleFiles.Limit` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/search` | `LegacyConsoleFiles.Search` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/search/{value}` | `LegacyConsoleFiles.Search` | Консоль и плагины за флагом, nginx → Java |
| PUT | `/rest/private/groups` | `LegacySaveGroup` | Консоль и плагины за флагом, nginx → Java |
| DELETE | `/rest/private/groups/{id}` | `LegacyRemoveGroup` | Консоль и плагины за флагом, nginx → Java |
| PUT | `/rest/private/icons` | `LegacySaveIcon` | Консоль и плагины за флагом, nginx → Java |
| DELETE | `/rest/private/icons/{id}` | `LegacyRemoveIcon` | Консоль и плагины за флагом, nginx → Java |
| DELETE | `/rest/plugins/messaging/{id}` | `LegacyDeletePluginHistory` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugins/messaging/private/purge/{days}` | `LegacyDeletePluginHistory` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/messaging/private/search` | `LegacySearchMessages` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugin/main/private/active` | `LegacyConsolePlugins` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugin/main/private/available` | `LegacyConsolePlugins` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugin/main/private/disabled` | `LegacyDisableConsolePlugins` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugin/main/public/registered` | `LegacyRegisteredPlugins` | Консоль и плагины за флагом, nginx → Java |
| DELETE | `/rest/plugins/push/private/{id}` | `LegacyDeletePluginHistory` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/plugins/push/private/purge/{days}` | `LegacyDeletePluginHistory` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/push/private/search` | `LegacySearchMessages` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/plugins/push/private/searchTasks` | `LegacySearchPushTasks` | Консоль и плагины за флагом, nginx → Java |
| PUT | `/rest/plugins/push/private/task` | `LegacySavePushTask` | Консоль и плагины за флагом, nginx → Java |
| DELETE | `/rest/plugins/push/private/task/{id}` | `LegacyDeletePluginHistory` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/settings` | `LegacyConsoleSettings` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/private/settings/design` | `LegacySaveDesignSettings` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/private/settings/lang` | `LegacySaveLanguageSettings` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/private/settings/misc` | `LegacySaveMiscSettings` | Консоль и плагины за флагом, nginx → Java |
| POST | `/rest/private/settings/userRoles/common` | `LegacySaveRoleSettings` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/users/{id}` | `LegacyConsoleUserDetails` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/users/all` | `LegacyConsoleUsers` | Консоль и плагины за флагом, nginx → Java |
| GET | `/rest/private/users/superadmin/all/{customerId}` | `LegacyConsoleUsers` | Консоль и плагины за флагом, nginx → Java |
| DELETE | `/rest/private/applications/{id}` | `LegacyFileWrites.DeleteApplication` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/applications/configurations` | `LegacyAndroidCommands.SaveApplicationLinks` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/applications/version/configurations` | `LegacyAndroidCommands.SaveApplicationLinks` | Команды, конфигурации и файлы за флагом, nginx → Java |
| DELETE | `/rest/private/applications/versions/{id}` | `LegacyFileWrites.DeleteApplication` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/applications/web` | `LegacySaveWebApplication` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/config-files` | `LegacyFileWrites.DirectUpload` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/configurations` | `LegacyAndroidCommands.SaveConfiguration` | Команды, конфигурации и файлы за флагом, nginx → Java |
| DELETE | `/rest/private/configurations/{id}` | `LegacyDeleteConfiguration` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/private/configurations/{id}` | `LegacyConfigurationDetails` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/configurations/application/upgrade` | `LegacyUpgradeConfiguration` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/configurations/copy` | `LegacyCopyConfiguration` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | `LegacyAndroidCommands.SaveDeviceInfoSettings` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/plugins/deviceinventory/private/scan` | `LegacyAndroidCommands.InventoryScan` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/plugins/deviceinventory/private/scan/{deviceNumber}` | `LegacyAndroidCommands.InventoryScan` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule` | `LegacyAndroidCommands.SaveLogRule` | Команды, конфигурации и файлы за флагом, nginx → Java |
| DELETE | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule/{id}` | `LegacyAndroidCommands.DeleteLogRule` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceremote/private/start` | `LegacyAndroidCommands.Remote` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/deviceremote/private/stop` | `LegacyAndroidCommands.Remote` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/lock` | `LegacyAndroidCommands.Reset` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/password` | `LegacyAndroidCommands.Reset` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/reboot` | `LegacyAndroidCommands.Reset` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/reset` | `LegacyAndroidCommands.Reset` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/plugins/devicereset/private/unlock` | `LegacyAndroidCommands.Reset` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/devices` | `LegacyAndroidCommands.SaveDevice` | Команды, конфигурации и файлы за флагом, nginx → Java |
| DELETE | `/rest/private/devices/{id}` | `LegacyRemoveDevices` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/devices/{id}/applicationSettings/notify` | `LegacyAndroidCommands.NotifyApplicationSettings` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/devices/deleteBulk` | `LegacyRemoveDevices` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/devices/groupBulk` | `LegacyDeviceGroupBulk` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/private/devices/number/{number}` | `LegacyDeviceByNumber` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/devices/search` | `LegacySearchDevices` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/private/web-ui-files/{filePath}` | `LegacyFileWrites.Download` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files/configurations` | `LegacyAndroidCommands.SaveFileConfigurations` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files/raw` | `LegacyFileWrites.UploadRaw` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files/remove` | `LegacyFileWrites.Remove` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files/update` | `LegacyFileWrites.Update` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/icon-files` | `LegacyFileWrites.DirectUpload` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/plugins/messaging/private/send` | `LegacyAndroidCommands.Send` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/private/push` | `LegacyAndroidCommands.Send` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/plugins/push/private/send` | `LegacyAndroidCommands.Send` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/public/qr/{id}` | `LegacyProvisioning.QR` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/public/qr/json/{id}` | `LegacyProvisioning.QR` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/public/stats` | `LegacySaveUsageStats` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/users` | `LegacySaveUser` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/users/details` | `LegacySaveUserDetails` | Команды, конфигурации и файлы за флагом, nginx → Java |
| DELETE | `/rest/private/users/other/{id}` | `LegacyDeleteUser` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/users/superadmin/password` | `LegacySuperAdminPassword` | Команды, конфигурации и файлы за флагом, nginx → Java |
| PUT | `/rest/private/roles` | `LegacySaveRole` | Команды, конфигурации и файлы за флагом, nginx → Java |
| DELETE | `/rest/private/roles/{id}` | `LegacyDeleteRole` | Команды, конфигурации и файлы за флагом, nginx → Java |
| POST | `/rest/videos` | `LegacyVideos.Upload` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/videos/{fileName}` | `LegacyVideos.Download` | Команды, конфигурации и файлы за флагом, nginx → Java |
| GET | `/rest/swagger.json` | `legacySwagger` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/swagger.yaml` | `legacySwagger` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/private/applications/admin/common/{id}` | `LegacyFileWrites.MakeApplicationCommon` | Заключительный этап за флагом, nginx → Java |
| PUT | `/rest/private/applications/android` | `LegacyFileWrites.SaveAndroidApplication` | Заключительный этап за флагом, nginx → Java |
| PUT | `/rest/private/applications/versions` | `LegacyFileWrites.SaveAndroidVersion` | Заключительный этап за флагом, nginx → Java |
| POST | `/rest/public/auth/login` | `LegacySessions.Login` | Заключительный этап за флагом, nginx → Java |
| POST | `/rest/public/auth/logout` | `LegacySessions.Logout` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/public/auth/options` | `LegacySessions.Options` | Заключительный этап за флагом, nginx → Java |
| PUT | `/rest/private/customers` | `LegacyCustomerWrites.Save` | Заключительный этап за флагом, nginx → Java |
| DELETE | `/rest/private/customers/{id}` | `LegacyCustomerWrites.Delete` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/private/customers/impersonate/{id}` | `LegacySessions.Impersonate` | Заключительный этап за флагом, nginx → Java |
| POST | `/rest/private/web-ui-files` | `LegacyFileWrites.UploadApplication` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/plugins/messaging/public/status/{id}/{status}` | `LegacyMessageReceipt` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/public/passwordReset/canRecover` | `LegacyAccountRecovery.CanRecover` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/public/passwordReset/recover/{username}` | `LegacyAccountRecovery.Recover` | Заключительный этап за флагом, nginx → Java |
| POST | `/rest/public/passwordReset/reset` | `LegacyAccountRecovery.ResetPassword` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/public/passwordReset/settings/{token}` | `LegacyAccountRecovery.ResetSettings` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/public/files/{filePath}` | `410 Gone` | Устаревший API, используйте `/files/*`, nginx → Java |
| POST | `/rest/public/applications/upload` | `LegacyFileWrites.DeviceApplicationUpload` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/public/signup/canSignup` | `LegacyAccountRecovery.CanSignup` | Заключительный этап за флагом, nginx → Java |
| POST | `/rest/public/signup/complete` | `LegacyAccountRecovery.Complete` | Заключительный этап за флагом, nginx → Java |
| POST | `/rest/public/signup/verifyEmail` | `LegacyAccountRecovery.VerifyEmail` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/public/signup/verifyToken/{token}` | `LegacyAccountRecovery.VerifyToken` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/private/summary/devices` | `LegacyDeviceSummary` | Заключительный этап за флагом, nginx → Java |
| POST | `/rest/private/update` | `LegacyUpdates.Apply` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/private/update/check` | `LegacyUpdates.Check` | Заключительный этап за флагом, nginx → Java |
| GET | `/rest/private/users/impersonate/{id}` | `LegacySessions.Impersonate` | Заключительный этап за флагом, nginx → Java |
