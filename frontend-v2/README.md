# Singularity MDM Console

The React and TypeScript console manages Android and Windows devices. Use Node.js 22.12 or later and npm.

## Run a demo

From `frontend-v2`, run `npm ci` and `npm run dev`. Open the URL printed by Vite. In mock mode only, enter `admin` in both fields. Demo data stays in the browser.

## Use the Go API

Copy [.env.example](.env.example) to `.env.local`, set `VITE_USE_MOCK=false` and point both `VITE_BACKEND_URL` and `VITE_WINDOWS_BACKEND_URL` at the API. For a [local Compose deployment](../deploy/compose.yaml), use `http://localhost:8080`. Restart Vite.

Run `npm run lint` to check the code. Run `npm run build` to produce `dist/` using [.env.production](.env.production). Every `VITE_` value is visible in the browser.

[Platform documentation](../README.md)
