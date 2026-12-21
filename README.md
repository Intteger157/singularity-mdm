<p align="center"><img src="frontend-v2/public/logo.svg" width="92" alt=""></p>
<h1 align="center">Singularity MDM</h1>
<p align="center"><strong>Self-hosted device management for Android and Windows</strong></p>
<p align="center">
  <a href="#start">Quick start</a> ·
  <a href="deploy/README.md#network">HTTPS &amp; nginx</a> ·
  <a href="#devices">First device</a> ·
  <a href="https://github.com/Intteger157/singularity-mdm-agent-android">Android agent</a> ·
  <a href="https://github.com/Intteger157/singularity-mdm-agent-windows">Windows agent</a>
</p>

Enroll devices, assign policies, distribute software and check the results in one web console. A single Go service manages both platforms and stores their inventory and configuration in PostgreSQL.

| | Android | Windows |
| --- | --- | --- |
| **Enrollment** | QR provisioning with a signed launcher | Autopilot or an enrollment MSI |
| **Configuration** | Kiosk mode, home screen, apps and files | Policies, registry settings, apps and files |
| **Support** | Inventory, logs and optional aPuppet integration | Inventory, terminal, processes and file explorer |

<a id="start"></a>
## Quick start

For a **new installation** use a Linux x86-64 host with Docker Engine, Docker Compose v2 or later, Git, Bash and OpenSSL. Allow outbound HTTPS for images, source code and build dependencies. The installer prompts for a new administrator password (12–128 bytes).

```bash
git clone https://github.com/Intteger157/singularity-mdm.git
cd singularity-mdm/deploy
bash install.sh https://mdm.example.com
```

Replace `mdm.example.com` with the hostname your devices will use. For a **local demo**, run `bash install.sh` without an address and open [localhost:8080](http://localhost:8080). Choose the final hostname before enrolling devices. Existing installations have a [separate migration procedure](deploy/README.md#upgrade).

The installer generates local secrets, builds the server and console, initializes PostgreSQL, and **builds and signs the Android APK**. It registers the APK as the main app for the **Default** configuration. The build jobs exit when they finish.

| Running container | Role |
| --- | --- |
| `gateway` | nginx on `127.0.0.1:8080`, the only published port |
| `frontend-v2` | React console |
| `server-windows` | Go API for **both** Android and Windows |
| `postgresql` | Device records, policies and jobs |

```bash
docker compose ps
curl -fsS http://127.0.0.1:8080/rest/windows/health
```

> [!IMPORTANT]
> For real devices, finish [HTTPS setup with the host nginx template](deploy/README.md#network), then sign in as **admin** at your public address. Back up `deploy/.env` and `deploy/volumes/android-private/` securely. The signing key is required for future launcher updates.

<a id="devices"></a>
## Enroll your first device

**Android** · Select the **Default** configuration, check the launcher and admin receiver, then open the enrollment QR code. Scan it during initial setup on a company-owned test device. The device downloads the signed APK from your server. [Build a custom launcher →](https://github.com/Intteger157/singularity-mdm-agent-android)

**Windows** · Open **Devices → Windows → Add device**. Run the generated build command in PowerShell from the [Windows agent checkout](https://github.com/Intteger157/singularity-mdm-agent-windows). Use the enrollment MSI for a new PC or upload the EXE for Autopilot.

Check the device's last sync time, agent version and assigned configuration before rolling out policies.

## Architecture

```mermaid
flowchart LR
    Clients[Browsers and devices] -->|HTTPS| Host[Host nginx]
    Host -->|127.0.0.1:8080| Gateway[Compose gateway]
    Gateway --> UI[React console]
    Gateway --> API[Go API]
    API --> DB[(PostgreSQL)]
    API --> Files[Apps and files]
    API -.-> MQTT[Optional MQTT broker]
```

[Deployment and backups](deploy/README.md) · [Console development](frontend-v2/README.md) · [API migration reference](deploy/ROUTE-MIGRATION.md)

## Development

Use the Go version in [go.mod](server-windows/go.mod) and Node.js 22.12+ with npm. From the repository root, run

```bash
(cd server-windows && go test ./... && go build .)
(cd frontend-v2 && npm ci && npm run build && npm run lint)
```

Set `HMDM_TEST_DATABASE_URL` to a dedicated PostgreSQL database for integration tests. Tests recreate their own schemas.

## Credits

Singularity MDM is based on [Headwind MDM](https://h-mdm.com). The Go backend implements the client APIs and supports the existing PostgreSQL schema.

[Apache License 2.0](LICENSE) · [NOTICE](NOTICE)
