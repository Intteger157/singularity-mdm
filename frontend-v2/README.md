# Singularity MDM Console

Консоль для Android и Windows на React, TypeScript и Vite. Для локальной работы используйте Node.js 22.12+ и npm.

## Демонстрация

Из каталога `frontend-v2` выполните `npm ci` и `npm run dev`. Откройте адрес из вывода Vite. В демонстрационном режиме логин и пароль — `admin`. Пример данных живёт в браузере.

## Подключение к серверу

Скопируйте [пример](.env.example) в `.env.local`, задайте `VITE_USE_MOCK=false` и укажите адрес Go API в `VITE_BACKEND_URL` и `VITE_WINDOWS_BACKEND_URL`. Для локального [Compose](../deploy/compose.yaml) укажите в обеих переменных `http://localhost:8080`. Перезапустите Vite.

В сборке `npm run build` действуют настройки [.env.production](.env.production). Готовая консоль находится в `dist/`. Проверить код можно через `npm run lint`. Все значения с префиксом `VITE_` доступны браузеру.

[Документация платформы](../README.md)
