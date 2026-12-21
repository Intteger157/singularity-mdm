# Deploy Singularity MDM

[Quick start](../README.md#start) · [HTTPS](#network) · [Android signing](#android) · [Backups](#backups) · [Migration](#upgrade)

Run commands from `deploy/` on the Docker host. The installer targets a fresh Linux x86-64 installation with the server at the root of a dedicated hostname.

## First installation

```bash
bash install.sh https://mdm.example.com
```

The installer creates `.env` from the [template](.env.example), generates independent random values, builds both application images and waits for PostgreSQL. It runs `db-bootstrap` on a fresh database and prompts for the initial admin password. For unattended setup, supply `HMDM_BOOTSTRAP_ADMIN_PASSWORD` through a protected environment.

On a new installation the [Android jobs](compose.android.yaml) fetch the pinned agent revision, build the release, sign it offline and register it in PostgreSQL. The [runtime stack](compose.yaml) has four services. Only the gateway publishes a port. PostgreSQL and the Go API stay on the Compose network.

If a download fails, correct the network issue and rerun the same command. Existing credentials and assigned launchers are preserved. After an interrupted process, remove an empty `.install-lock` only after confirming the installer has stopped.

<a id="network"></a>
## Expose the service over HTTPS

The host nginx terminates TLS and forwards **all paths** to the Compose gateway on `127.0.0.1:8080`. The [gateway](nginx/default.conf) handles the console, REST endpoints, file downloads, WebSockets and long polling. A single host proxy is enough.

### 1. Prepare DNS and the firewall

Point the hostname at this host. Allow inbound TCP 80 and 443. Keep the gateway bound to loopback. The templates listen on IPv4. For an AAAA record, add matching IPv6 listeners to both templates and test IPv6 reachability. Use the same hostname you passed to `install.sh`.

Check `PUBLIC_BASE_URL` and `GO_ANDROID_BASE_URL` in the private `.env`. Both should equal `https://mdm.example.com` with your hostname, and `PUBLIC_PROTOCOL` should be `https`. Keep `GATEWAY_BIND=127.0.0.1` and `GATEWAY_PORT=8080` for the supplied proxy configuration.

### 2. Obtain a certificate

This example uses Debian or Ubuntu with nginx, Certbot and an enabled `/etc/nginx/conf.d/*.conf` include. Use a new virtual host. If the hostname is already served, merge the relevant locations into its existing configuration. Skip the temporary site when you already have a valid certificate.

```bash
domain=mdm.example.com
sudo apt-get install nginx certbot
sudo mkdir -p /var/www/letsencrypt
sed "s/mdm\.example\.com/$domain/g" nginx/acme.conf | sudo tee /etc/nginx/conf.d/singularity-mdm.conf >/dev/null
sudo nginx -t && sudo systemctl reload nginx
sudo certbot certonly --webroot -w /var/www/letsencrypt -d "$domain"
```

### 3. Enable the HTTPS proxy

The [complete virtual host](nginx/host.conf) keeps the ACME challenge reachable, redirects HTTP, overwrites forwarded headers, supports WebSocket upgrades and allows large uploads. Adjust the certificate paths if your certificate manager uses different filenames.

```bash
sed "s/mdm\.example\.com/$domain/g" nginx/host.conf | sudo tee /etc/nginx/conf.d/singularity-mdm.conf >/dev/null
sudo nginx -t && sudo systemctl reload nginx
curl -fsS "https://$domain/rest/windows/health"
sudo certbot renew --dry-run
```

Configure your certificate manager to reload nginx after a successful renewal. For Certbot, an executable script in `/etc/letsencrypt/renewal-hooks/deploy/` can run `nginx -t && systemctl reload nginx`.

### 4. Verify from a device network

Open the console on the public hostname. Confirm that enrollment URLs use HTTPS, download the APK and test an interactive session. For an existing HAProxy edge, use the same loopback upstream, set the original host and HTTPS scheme, preserve WebSocket upgrades and allow long tunnel timeouts. Avoid running two listeners on the same host ports.

| Symptom | Check |
| --- | --- |
| 502 from the host | Run `docker compose ps` and `curl -fsS http://127.0.0.1:8080/rest/windows/health` on the host. |
| QR contains localhost | Check both base URLs, the application's stored download URL and the configuration's launcher URL. A local demo points to the host itself. |
| Terminal disconnects | Check HTTP/1.1 upgrade headers and idle timeouts on every proxy. |
| Upload fails with 413 | Check the body size limits on both nginx layers. |

<a id="android"></a>
## Android signing and updates

The [build script](android/build.sh) checks out a specific [Android agent](https://github.com/Intteger157/singularity-mdm-agent-android) commit. The builder receives the server address and has no access to the database or signing directory. The [signer](android/sign.sh) uses a network-disabled container and verifies the APK before publishing it.

| Location | Contents |
| --- | --- |
| `volumes/android-private/` | Private PKCS#12 keystore, password and signed copy. Back up securely. |
| `volumes/android-build/out/` | Temporary unsigned output |
| `volumes/files/singularity-android/` | Signed APK for device downloads |

The [registration transaction](android/register.sql) links the APK, its SHA-256 checksum and `com.hmdm.launcher.AdminReceiver` to the default configuration. The launcher uses polling by default. The APK contains the public server URL. The installer leaves the optional library key and shared request signature unset.

For updates, build a newer version with a higher version code and sign it with the original key. Upload the signed APK as a new version of `com.hmdm.launcher` in the console. Test an assignment before changing the main application across the fleet. If the original signing identity is lost, Android may require reprovisioning.

### Optional MQTT and remote control

The [MQTT overlay](compose.mqtt.yaml) requires a separately configured launcher. Set its `MDM_REQUEST_SIGNATURE` to the deployment's `GO_ANDROID_HASH_SECRET` when legacy request signatures or MQTT are required. APK contents are recoverable. Keep these values separate from other credentials.

Create `volumes/mqtt/passwd` with `mosquitto_passwd`. The [ACL](mqtt/acl) lets `hmdm` subscribe and `admin` publish. The compatible launcher's subscriber password is the uppercase hexadecimal SHA-1 of `hmdm` followed by the request signature. Choose a separate publisher password in `GO_ANDROID_MQTT_PASSWORD`. Give container UID 1883 read access to the password file.

```bash
docker compose -f compose.yaml -f compose.mqtt.yaml up -d --build --wait
```

Port 31000 binds to loopback by default. Use a protected network compatible with the launcher for raw MQTT. The HTTP proxy does not handle this port. Android remote control also needs a separately deployed aPuppet client and Janus service.

<a id="backups"></a>
## Operations and backups

- Use `docker compose up -d --wait` for a routine start and `docker compose stop` to stop the stack. The Android jobs only run during installation.
- Back up PostgreSQL with `pg_dump` or a consistent database snapshot. Preserve `volumes/files`, `volumes/video`, `volumes/go-config`, the private signing directory and `.env`. Test restoration in isolation.
- For BitLocker recovery escrow, set `WINDOWS_BITLOCKER_ESCROW_KEY` to 32 random bytes encoded in Base64. Store a protected copy separately from the database.
- Use individual Windows credentials. During an old-agent migration only, configure `LEGACY_AGENT_TOKEN` privately and temporarily enable `ALLOW_LEGACY_AGENT_TOKENS=true`. Remove both after migration.
- Keep environment files, enrollment installers, signing material, database exports and logs private. Inspect logs locally and redact device identifiers, URLs and credentials before sharing.

<a id="upgrade"></a>
## Migrate an existing installation

Restore a copy of the database and files on an isolated host. Preserve server URLs, signing identities, deployed APK paths, authentication values and MQTT settings. Supply your existing configuration in `.env`. Check the schema before starting background work.

```bash
docker compose build
docker compose up -d --wait postgresql
docker compose run --rm server-windows db-check
```

Normal server startup runs migrations. Verify login, device synchronization, application downloads, enrollment and recovery from backup before switching traffic. Keep the previous stack available for rollback. See the [API compatibility reference](ROUTE-MIGRATION.md).
