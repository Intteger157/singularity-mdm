# API migration reference

This inventory maps the Headwind MDM Java endpoints to the Go service. It records the migration snapshot. For the current installation, [Compose](compose.yaml) sets the feature flags and [nginx](nginx/default.conf) routes requests to Go or the web console.

## Gateway

| Request | Destination |
| --- | --- |
| `/api/windows/enroll`, `/rest/windows/enroll` | Go enrollment script |
| `/api/public/`, `/api/windows/`, `/rest/windows/` | Go public and Windows APIs |
| `/api/terminal/`, `/api/taskmgr/`, `/api/filexplorer/` | Go WebSocket relays |
| `/api/android/`, `/rest/android/`, `/api/sso/`, `/rest/sso/`, `/api/auth/`, `/rest/auth/` | Go console APIs |
| `/storage/`, `/rest/`, `/files/` | Go storage, legacy endpoints and device downloads |
| Remaining paths | [React history fallback](../frontend-v2/nginx.conf) |

## Cutover checklist

1. Restore a consistent database and file snapshot on a separate host. Preserve the client-facing hostname, context prefix, signing identities, download paths and MQTT settings. Run `db-check` before normal startup. Use [the migration guide](README.md#upgrade) for the commands.
2. Check device and console access policies. Map the original address restrictions to `GO_LEGACY_DEVICE_ALLOWED_IPS` and `GO_LEGACY_CONSOLE_ALLOWED_IPS`. Review `GO_LEGACY_TRUSTED_PROXIES` and `GO_LEGACY_CLIENT_IP_HEADER` before relying on forwarded addresses.
3. Compare HTTP methods, headers, status codes, response bodies, authorization and data changes. Test mutations on disposable devices. Keep a single active writer for each route. Verify rollback with the backup.
4. Exercise JWT login, profile and password changes, scoped device search, application catalog, file operations and audit events. Check SMTP delivery and recovery links if configured. Keep the existing JWT key for session continuity and recheck cookie sessions.
5. Verify the Go health endpoint at `/rest/windows/health`. Test with existing Android and Windows clients before moving traffic.

## Android launcher contract

The paths below use the root context. Preserve the old external prefix for clients provisioned with a project path. Compare the deployed [launcher](https://github.com/Intteger157/singularity-mdm-agent-android) against this list.

| Method | Path | Check |
| --- | --- | --- |
| GET | `/rest/public/sync/configuration/{number}` | Existing device configuration and permitted enrollment |
| POST | `/rest/public/sync/configuration/{number}` | Enrollment options and response signature |
| POST | `/rest/public/sync/info` | Inventory, previous number, external IP, app and file status |
| POST | `/rest/public/sync/applicationSettings/{number}` | Merge settings by package, key and timestamp |
| GET | `/rest/notifications/device/{number}` | Periodic notification queue |
| GET | `/rest/notification/polling/{number}` | Long polling, signature, timeout and delivery |
| GET | `/rest/plugins/devicelog/log/rules/{number}` | Log collection rules |
| POST | `/rest/plugins/devicelog/log/list/{number}` | Log upload |
| PUT | `/rest/plugins/deviceinfo/deviceinfo/public/{number}` | Extended inventory |
| PUT | `/rest/plugins/devicelocations/public/update/{number}` | Client declaration only. Verify support for the deployed client. |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/device/{number}` | Extended inventory settings |
| POST | `/rest/plugins/devicereset/public/{number}` | Reset acknowledgement |
| POST | `/rest/plugins/devicereset/public/reboot/{number}` | Reboot acknowledgement |
| POST | `/rest/plugins/devicereset/public/password/{number}` | Password change acknowledgement |
| POST | `/rest/plugins/deviceremote/public/launch/{number}` | Start remote session |
| POST | `/rest/plugins/deviceremote/public/stop/{number}` | Stop remote session |
| GET | `/rest/plugins/deviceremote/public/session/{number}` | Read active aPuppet session |
| POST | `/rest/plugins/deviceremote/public/status/{number}` | Report aPuppet status |
| GET | `/files/*` | Existing APKs and managed files |

### Configuration, commands and files

- `GO_ANDROID_SYNC_ENABLED` covers inventory and app settings. `GO_ANDROID_CONFIGURATION_ENABLED` controls enrollment and configuration delivery. Check `GO_ANDROID_BASE_URL`, `GO_ANDROID_LEGACY_CONTEXT_PATH` and the launcher's signature settings.
- Verify both notification polling and long polling. Set the proxy timeout above `GO_ANDROID_POLLING_TIMEOUT_SECONDS`. Check command delivery and acknowledgement against the PostgreSQL queues. Enable MQTT only with a compatible broker and client.
- Use `GO_ANDROID_FILES_DIR` for downloads and `GO_LEGACY_FILE_WRITE_DIR` for uploads. Both mounts should point to the same managed files when using the default layout. Test APK checksums and downloads with the main application selected.
- Check plugin logging, device inventory, remote status and administration. The public remote endpoints handle session state. aPuppet uses a separate Janus transport for `/janus`, `/janus/{session}` and `/janus/{session}/{handle}`. Preserve the URLs already provisioned on clients.

## Windows agent contract

Verify bootstrap, registration, device credential renewal, inventory and policy sync. Test file transfer, terminal and process relays through the TLS proxy. Confirm that a managed upgrade preserves the device identity. See the [Windows agent documentation](https://github.com/Intteger157/singularity-mdm-agent-windows).

## Historical Java routes

The inventory includes 181 JAX-RS entries, two servlet routes and two Swagger URLs. One retired endpoint returns `410 Gone`. A flag indicates a compatibility group controlled by server settings.

| Method | Path | Implementation | Go equivalent |
| --- | --- | --- | --- |
| GET | `/rest/notification/polling/{number}` | `LongPollingServlet` | Go (flagged) |
| GET | `/files/*` | `DownloadFilesServlet` | Go (flagged) |
| GET | `/rest/swagger.json` | Swagger `ApiListingResource`, registered in `HMDMApplication` | `legacySwagger` |
| GET | `/rest/swagger.yaml` | Swagger `ApiListingResource`, registered in `HMDMApplication` | `legacySwagger` |

| Method | Path | Java handler | Go equivalent |
| --- | --- | --- | --- |
| DELETE | `/rest/private/applications/{id}` | `ApplicationResource.removeApplication` | `LegacyFileWrites.DeleteApplication` |
| GET | `/rest/private/applications/{id}` | `ApplicationResource.getApplication` | Go (flagged) |
| GET | `/rest/private/applications/{id}/versions` | `ApplicationResource.getAllApplicationVersions` | Go (flagged) |
| GET | `/rest/private/applications/admin/common/{id}` | `ApplicationResource.turnApplicationIntoCommon` | `LegacyFileWrites.MakeApplicationCommon` |
| GET | `/rest/private/applications/admin/search` | `ApplicationResource.getAllAdminApplications` | Go (flagged) |
| GET | `/rest/private/applications/admin/search/{value}` | `ApplicationResource.searchAdminApplications` | Go (flagged) |
| PUT | `/rest/private/applications/android` | `ApplicationResource.updateApplication` | `LegacyFileWrites.SaveAndroidApplication` |
| POST | `/rest/private/applications/autocomplete` | `ApplicationResource.getApplicationsForAutocomplete` | Go (flagged) |
| POST | `/rest/private/applications/configurations` | `ApplicationResource.updateApplicationConfigurations` | `LegacyAndroidCommands.SaveApplicationLinks` |
| GET | `/rest/private/applications/configurations/{id}` | `ApplicationResource.getApplicationConfigurations` | Go (flagged) |
| GET | `/rest/private/applications/search` | `ApplicationResource.getAllApplications` | Go (flagged) |
| GET | `/rest/private/applications/search/{value}` | `ApplicationResource.searchApplications` | Go (flagged) |
| PUT | `/rest/private/applications/validatePkg` | `ApplicationResource.validateApplication` | Go (flagged) |
| GET | `/rest/private/applications/version/{id}/configurations` | `ApplicationResource.getApplicationVersionConfigurations` | Go (flagged) |
| POST | `/rest/private/applications/version/configurations` | `ApplicationResource.updateApplicationVersionConfigurations` | `LegacyAndroidCommands.SaveApplicationLinks` |
| PUT | `/rest/private/applications/versions` | `ApplicationResource.updateApplicationVersion` | `LegacyFileWrites.SaveAndroidVersion` |
| DELETE | `/rest/private/applications/versions/{id}` | `ApplicationResource.removeApplicationVersion` | `LegacyFileWrites.DeleteApplication` |
| PUT | `/rest/private/applications/web` | `ApplicationResource.updateWebApplication` | `LegacySaveWebApplication` |
| POST | `/rest/plugins/audit/private/log/search` | `AuditResource.getLogs` | Go (flagged) |
| POST | `/rest/public/auth/login` | `AuthResource.login` | `LegacySessions.Login` |
| POST | `/rest/public/auth/logout` | `AuthResource.logout` | `LegacySessions.Logout` |
| GET | `/rest/public/auth/options` | `AuthResource.options` | `LegacySessions.Options` |
| POST | `/rest/private/config-files` | `ConfigurationFileResource.uploadConfigurationFile` | `LegacyFileWrites.DirectUpload` |
| PUT | `/rest/private/configurations` | `ConfigurationResource.updateConfiguration` | `LegacyAndroidCommands.SaveConfiguration` |
| DELETE | `/rest/private/configurations/{id}` | `ConfigurationResource.removeConfiguration` | `LegacyDeleteConfiguration` |
| GET | `/rest/private/configurations/{id}` | `ConfigurationResource.getConfigurationById` | `LegacyConfigurationDetails` |
| PUT | `/rest/private/configurations/application/upgrade` | `ConfigurationResource.upgradeConfiguration` | `LegacyUpgradeConfiguration` |
| GET | `/rest/private/configurations/applications` | `ConfigurationResource.getAllApplications` | Go (flagged) |
| GET | `/rest/private/configurations/applications/{id}` | `ConfigurationResource.getConfigurationApplications` | Go (flagged) |
| POST | `/rest/private/configurations/autocomplete` | `ConfigurationResource.getConfigurations` | Go (flagged) |
| PUT | `/rest/private/configurations/copy` | `ConfigurationResource.copyConfiguration` | `LegacyCopyConfiguration` |
| GET | `/rest/private/configurations/list` | `ConfigurationResource.getAllConfigurationNames` | Go (flagged) |
| GET | `/rest/private/configurations/search` | `ConfigurationResource.getAllConfigurations` | Go (flagged) |
| GET | `/rest/private/configurations/search/{value}` | `ConfigurationResource.searchConfigurations` | Go (flagged) |
| PUT | `/rest/private/customers` | `CustomerResource.updateCustomer` | `LegacyCustomerWrites.Save` |
| DELETE | `/rest/private/customers/{id}` | `CustomerResource.removeCustomer` | `LegacyCustomerWrites.Delete` |
| GET | `/rest/private/customers/{id}/edit` | `CustomerResource.getCustomerForUpdate` | Go (flagged) |
| GET | `/rest/private/customers/impersonate/{id}` | `CustomerResource.impersonateCustomer` | `LegacySessions.Impersonate` |
| GET | `/rest/private/customers/prefix/{prefix}/used` | `CustomerResource.validatePrefix` | Go (flagged) |
| GET | `/rest/private/customers/search` | `CustomerResource.getAllCustomers` | Go (flagged) |
| POST | `/rest/private/customers/search` | `CustomerResource.searchCustomers` | Go (flagged) |
| GET | `/rest/private/customers/search/{value}` | `CustomerResource.searchCustomers` | Go (flagged) |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/device/{deviceNumber}` | `DeviceInfoPluginSettingsResource.lookupDevices` | Go (flagged) |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | `DeviceInfoPluginSettingsResource.getSettings` | Go (flagged) |
| PUT | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | `DeviceInfoPluginSettingsResource.saveSettings` | `LegacyAndroidCommands.SaveDeviceInfoSettings` |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/{deviceNumber}` | `DeviceInfoResource.getDeviceDetailedInfo` | Go (flagged) |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/export` | `DeviceInfoResource.exportDevices` | Go (flagged) |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/search/device` | `DeviceInfoResource.lookupDevices` | Go (flagged) |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/search/dynamic` | `DeviceInfoResource.getPhotos` | Go (flagged) |
| PUT | `/rest/plugins/deviceinfo/deviceinfo/public/{deviceNumber}` | `DeviceInfoResource.saveDeviceInfo` | Go (flagged) |
| GET | `/rest/plugins/deviceinventory/private/{deviceNumber}` | `DeviceInventoryResource.getInventory` | Go (flagged) |
| POST | `/rest/plugins/deviceinventory/private/scan` | `DeviceInventoryResource.requestScanPost` | `LegacyAndroidCommands.InventoryScan` |
| GET | `/rest/plugins/deviceinventory/private/scan/{deviceNumber}` | `DeviceInventoryResource.requestScan` | `LegacyAndroidCommands.InventoryScan` |
| POST | `/rest/plugins/deviceinventory/public/upload` | `DeviceInventoryResource.uploadInventory` | Go (flagged) |
| GET | `/rest/plugins/devicelocation/private/{deviceNumber}` | `DeviceLocationResource.getLocation` | Go (flagged) |
| GET | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `DeviceLogPluginSettingsResource.getSettings` | Go (flagged) |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `DeviceLogPluginSettingsResource.saveMainSettings` | Go (flagged) |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule` | `DeviceLogPluginSettingsResource.saveSettingsRule` | `LegacyAndroidCommands.SaveLogRule` |
| DELETE | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule/{id}` | `DeviceLogPluginSettingsResource.removeRule` | `LegacyAndroidCommands.DeleteLogRule` |
| POST | `/rest/plugins/devicelog/log/list/{deviceNumber}` | `DeviceLogResource.uploadLogs` | Go (flagged) |
| POST | `/rest/plugins/devicelog/log/private/search` | `DeviceLogResource.getLogs` | Go (flagged) |
| POST | `/rest/plugins/devicelog/log/private/search/export` | `DeviceLogResource.exportLogs` | Go (flagged) |
| GET | `/rest/plugins/devicelog/log/rules/{deviceNumber}` | `DeviceLogResource.getDeviceLogRules` | Go (flagged) |
| GET | `/rest/plugins/deviceremote/private/settings` | `DeviceRemoteResource.getSettings` | Go (flagged) |
| PUT | `/rest/plugins/deviceremote/private/settings` | `DeviceRemoteResource.saveSettings` | Go (flagged) |
| PUT | `/rest/plugins/deviceremote/private/start` | `DeviceRemoteResource.startSession` | `LegacyAndroidCommands.Remote` |
| GET | `/rest/plugins/deviceremote/private/status/{deviceId}` | `DeviceRemoteResource.getStatus` | Go (flagged) |
| PUT | `/rest/plugins/deviceremote/private/stop` | `DeviceRemoteResource.stopSession` | `LegacyAndroidCommands.Remote` |
| POST | `/rest/plugins/deviceremote/public/launch/{number}` | `DeviceRemoteResource.confirmLaunch` | Go (flagged) |
| GET | `/rest/plugins/deviceremote/public/session/{number}` | `DeviceRemoteResource.getSessionForDevice` | Go (flagged) |
| POST | `/rest/plugins/deviceremote/public/status/{number}` | `DeviceRemoteResource.reportStatus` | Go (flagged) |
| POST | `/rest/plugins/deviceremote/public/stop/{number}` | `DeviceRemoteResource.confirmStop` | Go (flagged) |
| PUT | `/rest/plugins/devicereset/private/lock` | `DeviceResetResource.requestLock` | `LegacyAndroidCommands.Reset` |
| PUT | `/rest/plugins/devicereset/private/password` | `DeviceResetResource.requestPasswordReset` | `LegacyAndroidCommands.Reset` |
| PUT | `/rest/plugins/devicereset/private/reboot` | `DeviceResetResource.requestReboot` | `LegacyAndroidCommands.Reset` |
| PUT | `/rest/plugins/devicereset/private/reset` | `DeviceResetResource.requestReset` | `LegacyAndroidCommands.Reset` |
| GET | `/rest/plugins/devicereset/private/status/{deviceId}` | `DeviceResetResource.getStatus` | Go (flagged) |
| PUT | `/rest/plugins/devicereset/private/unlock` | `DeviceResetResource.requestUnlock` | `LegacyAndroidCommands.Reset` |
| POST | `/rest/plugins/devicereset/public/{number}` | `DeviceResetResource.confirmReset` | Go (flagged) |
| POST | `/rest/plugins/devicereset/public/password/{number}` | `DeviceResetResource.confirmPasswordReset` | Go (flagged) |
| POST | `/rest/plugins/devicereset/public/reboot/{number}` | `DeviceResetResource.confirmReboot` | Go (flagged) |
| PUT | `/rest/private/devices` | `DeviceResource.updateDevice` | `LegacyAndroidCommands.SaveDevice` |
| DELETE | `/rest/private/devices/{id}` | `DeviceResource.removeDevice` | `LegacyRemoveDevices` |
| GET | `/rest/private/devices/{id}/applicationSettings` | `DeviceResource.getDeviceApplicationSettings` | Go (flagged) |
| POST | `/rest/private/devices/{id}/applicationSettings` | `DeviceResource.saveDeviceApplicationSettings` | Go (flagged) |
| POST | `/rest/private/devices/{id}/applicationSettings/notify` | `DeviceResource.notifyDevicesOnUpdate` | `LegacyAndroidCommands.NotifyApplicationSettings` |
| POST | `/rest/private/devices/{id}/description` | `DeviceResource.saveDeviceDescription` | Go (flagged) |
| POST | `/rest/private/devices/autocomplete` | `DeviceResource.getDevicesForAutocomplete` | Go (flagged) |
| POST | `/rest/private/devices/deleteBulk` | `DeviceResource.removeBulkDevices` | `LegacyRemoveDevices` |
| POST | `/rest/private/devices/groupBulk` | `DeviceResource.updateDeviceGroupBulk` | `LegacyDeviceGroupBulk` |
| GET | `/rest/private/devices/number/{number}` | `DeviceResource.getDevice` | `LegacyDeviceByNumber` |
| POST | `/rest/private/devices/search` | `DeviceResource.getAllDevices` | `LegacySearchDevices` |
| POST | `/rest/private/web-ui-files` | `FilesResource.uploadFiles` | `LegacyFileWrites.UploadApplication` |
| GET | `/rest/private/web-ui-files/{filePath}` | `FilesResource.downloadFile` | `LegacyFileWrites.Download` |
| GET | `/rest/private/web-ui-files/apps/{url}` | `FilesResource.getApplicationsForFile` | Go (flagged) |
| POST | `/rest/private/web-ui-files/configurations` | `FilesResource.updateFileConfigurations` | `LegacyAndroidCommands.SaveFileConfigurations` |
| GET | `/rest/private/web-ui-files/configurations/{id}` | `FilesResource.getFileConfigurations` | Go (flagged) |
| GET | `/rest/private/web-ui-files/limit` | `FilesResource.getStorageLimit` | Go (flagged) |
| POST | `/rest/private/web-ui-files/raw` | `FilesResource.uploadFilesRaw` | `LegacyFileWrites.UploadRaw` |
| POST | `/rest/private/web-ui-files/remove` | `FilesResource.removeFile` | `LegacyFileWrites.Remove` |
| GET | `/rest/private/web-ui-files/search` | `FilesResource.getAllFiles` | Go (flagged) |
| GET | `/rest/private/web-ui-files/search/{value}` | `FilesResource.getFilesByName` | Go (flagged) |
| POST | `/rest/private/web-ui-files/update` | `FilesResource.updateFile` | `LegacyFileWrites.Update` |
| PUT | `/rest/private/groups` | `GroupResource.updateGroup` | Go (flagged) |
| DELETE | `/rest/private/groups/{id}` | `GroupResource.removeGroup` | Go (flagged) |
| POST | `/rest/private/groups/autocomplete` | `GroupResource.getGroupsForAutocomplete` | Go (flagged) |
| GET | `/rest/private/groups/search` | `GroupResource.getAllGroups` | Go (flagged) |
| GET | `/rest/private/groups/search/{value}` | `GroupResource.searchGroups` | Go (flagged) |
| POST | `/rest/private/hints/disable` | `HintResource.disableHints` | Go (flagged) |
| POST | `/rest/private/hints/enable` | `HintResource.enableHints` | Go (flagged) |
| GET | `/rest/private/hints/history` | `HintResource.getShownHints` | Go (flagged) |
| POST | `/rest/private/hints/history` | `HintResource.markHintAsShown` | Go (flagged) |
| POST | `/rest/private/icon-files` | `IconFileResource.uploadIconFile` | `LegacyFileWrites.DirectUpload` |
| PUT | `/rest/private/icons` | `IconResource.createIcon` | Go (flagged) |
| DELETE | `/rest/private/icons/{id}` | `IconResource.removeIcon` | Go (flagged) |
| GET | `/rest/private/icons/search` | `IconResource.getIcons` | Go (flagged) |
| GET | `/rest/private/icons/search/{value}` | `IconResource.searchIcons` | Go (flagged) |
| POST | `/rest/public/jwt/login` | `JWTAuthResource.login` | Feature flag |
| DELETE | `/rest/plugins/messaging/{id}` | `MessagingResource.removeDevice` | Go (flagged) |
| GET | `/rest/plugins/messaging/private/purge/{days}` | `MessagingResource.purgeMessages` | Go (flagged) |
| POST | `/rest/plugins/messaging/private/search` | `MessagingResource.getMessages` | Go (flagged) |
| POST | `/rest/plugins/messaging/private/send` | `MessagingResource.sendMessage` | `LegacyAndroidCommands.Send` |
| GET | `/rest/plugins/messaging/public/status/{id}/{status}` | `MessagingResource.setMessageStatus` | `LegacyMessageReceipt` |
| GET | `/rest/notifications/device/{deviceNumber}` | `NotificationResource.getPushMessages` | Go polling flag |
| GET | `/rest/public/passwordReset/canRecover` | `PasswordResetResource.canRecover` | `LegacyAccountRecovery.CanRecover` |
| GET | `/rest/public/passwordReset/recover/{username}` | `PasswordResetResource.recover` | `LegacyAccountRecovery.Recover` |
| POST | `/rest/public/passwordReset/reset` | `PasswordResetResource.updatePassword` | `LegacyAccountRecovery.ResetPassword` |
| GET | `/rest/public/passwordReset/settings/{token}` | `PasswordResetResource.getSettings` | `LegacyAccountRecovery.ResetSettings` |
| GET | `/rest/plugin/main/private/active` | `PluginResource.getActivePlugins` | Go (flagged) |
| GET | `/rest/plugin/main/private/available` | `PluginResource.getAvailablePlugins` | Go (flagged) |
| POST | `/rest/plugin/main/private/disabled` | `PluginResource.saveUsedPlugins` | Go (flagged) |
| GET | `/rest/plugin/main/public/registered` | `PluginResource.getRegisteredPlugins` | Go (flagged) |
| GET | `/rest/public/files/{filePath}` | `PublicFilesResource.downloadFile` | Retired, `410 Gone` |
| POST | `/rest/public/applications/upload` | `PublicResource.uploadFiles` | `LegacyFileWrites.DeviceApplicationUpload` |
| GET | `/rest/public/logo` | `PublicResource.getRebrandedLogo` | Go (flagged) |
| GET | `/rest/public/name` | `PublicResource.getRebranding` | Go (flagged) |
| POST | `/rest/private/push` | `PushApiResource.sendPush` | `LegacyAndroidCommands.Send` |
| DELETE | `/rest/plugins/push/private/{id}` | `PushResource.removeMessage` | Go (flagged) |
| GET | `/rest/plugins/push/private/purge/{days}` | `PushResource.purgeMessages` | Go (flagged) |
| POST | `/rest/plugins/push/private/search` | `PushResource.getMessages` | Go (flagged) |
| POST | `/rest/plugins/push/private/searchTasks` | `PushResource.getTasks` | Go (flagged) |
| POST | `/rest/plugins/push/private/send` | `PushResource.sendMessage` | `LegacyAndroidCommands.Send` |
| PUT | `/rest/plugins/push/private/task` | `PushResource.saveTask` | Go (flagged) |
| DELETE | `/rest/plugins/push/private/task/{id}` | `PushResource.removeTask` | Go (flagged) |
| GET | `/rest/public/qr/{id}` | `QRCodeResource.generateQRCode` | `LegacyProvisioning.QR` |
| GET | `/rest/public/qr/json/{id}` | `QRCodeResource.generateJSON` | `LegacyProvisioning.QR` |
| GET | `/rest/private/settings` | `SettingsResource.getSettings` | Go (flagged) |
| POST | `/rest/private/settings/design` | `SettingsResource.updateDefaultDesignSettings` | Go (flagged) |
| POST | `/rest/private/settings/lang` | `SettingsResource.updateLanguageSettings` | Go (flagged) |
| POST | `/rest/private/settings/misc` | `SettingsResource.updateMiscSettings` | Go (flagged) |
| GET | `/rest/private/settings/userRole/{roleId}` | `SettingsResource.getUserRoleSettings` | Go (flagged) |
| POST | `/rest/private/settings/userRoles/common` | `SettingsResource.updateUserRoleCommonSettings` | Go (flagged) |
| GET | `/rest/public/signup/canSignup` | `SignupResource.canSignup` | `LegacyAccountRecovery.CanSignup` |
| POST | `/rest/public/signup/complete` | `SignupResource.complete` | `LegacyAccountRecovery.Complete` |
| POST | `/rest/public/signup/verifyEmail` | `SignupResource.verifyEmail` | `LegacyAccountRecovery.VerifyEmail` |
| GET | `/rest/public/signup/verifyToken/{token}` | `SignupResource.verifyToken` | `LegacyAccountRecovery.VerifyToken` |
| PUT | `/rest/public/stats` | `StatsResource.saveStats` | `LegacySaveUsageStats` |
| GET | `/rest/private/summary/devices` | `SummaryResource.getDeviceStats` | `LegacyDeviceSummary` |
| POST | `/rest/public/sync/applicationSettings/{deviceId}` | `SyncResource.saveApplicationSettings` | Go (flagged) |
| GET | `/rest/public/sync/configuration/{deviceId}` | `SyncResource.getDeviceSetting` | Go configuration flag |
| POST | `/rest/public/sync/configuration/{deviceId}` | `SyncResource.enrollDevice` | Go configuration flag |
| POST | `/rest/public/sync/info` | `SyncResource.updateDeviceInfo` | Go (flagged) |
| POST | `/rest/private/update` | `UpdateResource.downloadUpdates` | `LegacyUpdates.Apply` |
| GET | `/rest/private/update/check` | `UpdateResource.checkUpdates` | `LegacyUpdates.Check` |
| PUT | `/rest/private/users` | `UserResource.updateUser` | `LegacySaveUser` |
| GET | `/rest/private/users/{id}` | `UserResource.getUserDetails` | Go (flagged) |
| GET | `/rest/private/users/all` | `UserResource.getUsers` | Go (flagged) |
| GET | `/rest/private/users/current` | `UserResource.getCurrentUserDetails` | JWT (flagged) |
| PUT | `/rest/private/users/current` | `UserResource.updatePassword` | JWT (flagged) |
| PUT | `/rest/private/users/details` | `UserResource.updateUserDetails` | `LegacySaveUserDetails` |
| GET | `/rest/private/users/impersonate/{id}` | `UserResource.login` | `LegacySessions.Impersonate` |
| DELETE | `/rest/private/users/other/{id}` | `UserResource.deleteUser` | `LegacyDeleteUser` |
| GET | `/rest/private/users/roles` | `UserResource.listUserRoles` | Go (flagged) |
| GET | `/rest/private/users/superadmin/all/{customerId}` | `UserResource.getCustomerUsersBySuperAdmin` | Go (flagged) |
| PUT | `/rest/private/users/superadmin/password` | `UserResource.updatePasswordBySuperAdmin` | `LegacySuperAdminPassword` |
| PUT | `/rest/private/roles` | `UserRoleResource.updateRole` | `LegacySaveRole` |
| DELETE | `/rest/private/roles/{id}` | `UserRoleResource.removeUserRole` | `LegacyDeleteRole` |
| GET | `/rest/private/roles/all` | `UserRoleResource.getAllRoles` | Go (flagged) |
| GET | `/rest/private/roles/permissions` | `UserRoleResource.getPermissions` | Go (flagged) |
| POST | `/rest/videos` | `VideosResource.uploadVideo` | `LegacyVideos.Upload` |
| GET | `/rest/videos/{fileName}` | `VideosResource.downloadVideo` | `LegacyVideos.Download` |

## Go routes

See [main.go](../server-windows/main.go), [console administration](../server-windows/legacy_console_admin_routes.go), [transition routes](../server-windows/legacy_transition_routes.go) and [final compatibility routes](../server-windows/legacy_final_routes.go). The snapshot includes explicitly registered HEAD requests.

| Method | Path | Go handler | Group |
| --- | --- | --- | --- |
| GET | `/storage/apps/*filepath` | `gin.Dir` | Static apps |
| HEAD | `/storage/apps/*filepath` | `gin.Dir` | Static apps |
| POST | `/rest/public/jwt/login` | `ConsolePasswordLogin` | Sign-in (flagged) |
| GET | `/rest/private/users/current` | `LegacyCurrentUser` | JWT (flagged) |
| PUT | `/rest/private/users/current` | [LegacyChangePassword](../server-windows/internal/handlers/legacy_password_change.go) | JWT (flagged) |
| POST | `/rest/public/sync/applicationSettings/{deviceId}` | [AndroidSyncApplicationSettings](../server-windows/internal/handlers/android_sync_settings.go) | Android sync (flagged) |
| POST | `/rest/public/sync/info` | [AndroidSyncInfo](../server-windows/internal/handlers/android_sync_info.go) | Android sync (flagged) |
| GET | `/rest/public/sync/configuration/{deviceId}` | [AndroidSyncConfiguration](../server-windows/internal/handlers/android_sync_configuration.go) | Configuration (flagged) |
| POST | `/rest/public/sync/configuration/{deviceId}` | [AndroidSyncConfiguration](../server-windows/internal/handlers/android_sync_configuration.go) | Enrollment (flagged) |
| GET | `/rest/notifications/device/{deviceNumber}` | [AndroidNotifications](../server-windows/internal/handlers/android_notifications.go) | Periodic polling (flagged) |
| GET | `/rest/notification/polling/{number}` | [AndroidLongPoll](../server-windows/internal/handlers/android_long_poll.go) | Long polling (flagged) |
| GET | `/files/*` | [AndroidLegacyDownload](../server-windows/internal/handlers/android_legacy_files.go) | Android files (flagged) |
| HEAD | `/files/*` | [AndroidLegacyDownload](../server-windows/internal/handlers/android_legacy_files.go) | Android files (flagged) |
| POST | `/rest/plugins/devicereset/public/{number}` | [AndroidFactoryResetAcknowledged](../server-windows/internal/handlers/android_legacy_plugins.go) | Android ACK (flagged) |
| POST | `/rest/plugins/devicereset/public/reboot/{number}` | [AndroidRebootAcknowledged](../server-windows/internal/handlers/android_legacy_plugins.go) | Android ACK (flagged) |
| POST | `/rest/plugins/devicereset/public/password/{number}` | [AndroidPasswordResetAcknowledged](../server-windows/internal/handlers/android_legacy_plugins.go) | Android ACK (flagged) |
| GET | `/rest/plugins/devicelog/log/rules/{deviceNumber}` | [AndroidLegacyLogRules](../server-windows/internal/handlers/android_legacy_log.go) | Android plugins (flagged) |
| POST | `/rest/plugins/devicelog/log/list/{deviceNumber}` | [AndroidLegacyUploadLogs](../server-windows/internal/handlers/android_legacy_log.go) | Android plugins (flagged) |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/device/{deviceNumber}` | [AndroidLegacyDeviceInfoSettings](../server-windows/internal/handlers/android_legacy_deviceinfo.go) | Android plugins (flagged) |
| PUT | `/rest/plugins/deviceinfo/deviceinfo/public/{deviceNumber}` | [AndroidLegacyUploadDeviceInfo](../server-windows/internal/handlers/android_legacy_deviceinfo.go) | Android plugins (flagged) |
| GET | `/rest/public/name` | [LegacyPublicName](../server-windows/internal/handlers/legacy_public.go) | Branding (flagged) |
| POST | `/rest/plugins/deviceremote/public/launch/{number}` | [AndroidLegacyRemoteLaunch](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote (flagged) |
| POST | `/rest/plugins/deviceremote/public/stop/{number}` | [AndroidLegacyRemoteStop](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote (flagged) |
| GET | `/rest/plugins/deviceremote/public/session/{number}` | [AndroidLegacyRemoteSession](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote (flagged) |
| POST | `/rest/plugins/deviceremote/public/status/{number}` | [AndroidLegacyRemoteReport](../server-windows/internal/handlers/android_legacy_remote.go) | Android Remote (flagged) |
| GET | `/rest/plugins/deviceremote/private/settings` | [LegacyAndroidRemoteSettings](../server-windows/internal/handlers/legacy_android_console.go) | Console JWT (flagged) |
| PUT | `/rest/plugins/deviceremote/private/settings` | [LegacyAndroidSaveRemoteSettings](../server-windows/internal/handlers/legacy_android_console.go) | Console JWT (flagged) |
| GET | `/rest/plugins/deviceremote/private/status/{deviceId}` | [LegacyAndroidRemoteStatus](../server-windows/internal/handlers/legacy_android_console.go) | Console JWT (flagged) |
| GET | `/rest/plugins/devicereset/private/status/{deviceId}` | [LegacyAndroidResetStatus](../server-windows/internal/handlers/legacy_android_console.go) | Console JWT (flagged) |
| GET | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | [LegacyAndroidConsoleDeviceInfoSettings](../server-windows/internal/handlers/legacy_android_console.go) | Console JWT (flagged) |
| GET | `/rest/public/logo` | [LegacyPublicLogo](../server-windows/internal/handlers/legacy_public.go) | Branding (flagged) |
| GET | `/rest/private/configurations/search` | [LegacyConfigurationSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| GET | `/rest/private/configurations/search/{value}` | [LegacyConfigurationSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| GET | `/rest/private/configurations/list` | [LegacyConfigurationNames](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| POST | `/rest/private/configurations/autocomplete` | [LegacyConfigurationNames](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| GET | `/rest/private/groups/search` | [LegacyGroupSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| GET | `/rest/private/groups/search/{value}` | [LegacyGroupSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| POST | `/rest/private/groups/autocomplete` | [LegacyGroupAutocomplete](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| GET | `/rest/private/icons/search` | [LegacyIconSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| GET | `/rest/private/icons/search/{value}` | [LegacyIconSearch](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| POST | `/rest/private/devices/autocomplete` | [LegacyDeviceAutocomplete](../server-windows/internal/handlers/legacy_console_lookups.go) | Console search (flagged) |
| GET | `/rest/private/applications/{id}` | [LegacyApplicationDetails](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/applications/{id}/versions` | [LegacyApplicationVersions](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/applications/admin/search` | [LegacyAdminApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/applications/admin/search/{value}` | [LegacyAdminApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| POST | `/rest/private/applications/autocomplete` | [LegacyApplicationAutocomplete](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/applications/configurations/{id}` | [LegacyApplicationConfigurations](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/applications/search` | [LegacyApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/applications/search/{value}` | [LegacyApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/applications/version/{id}/configurations` | [LegacyApplicationVersionConfigurations](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/configurations/applications` | [LegacyApplicationSearch](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/configurations/applications/{id}` | [LegacyConfigurationApplications](../server-windows/internal/handlers/legacy_console_catalog.go) | Catalog and settings (flagged) |
| GET | `/rest/private/customers/prefix/{prefix}/used` | [LegacyCustomerPrefixUsed](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| POST | `/rest/private/hints/disable` | [LegacyDisableHints](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| POST | `/rest/private/hints/enable` | [LegacyEnableHints](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| GET | `/rest/private/hints/history` | [LegacyHintHistory](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| POST | `/rest/private/hints/history` | [LegacyMarkHintShown](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| GET | `/rest/private/settings/userRole/{roleId}` | [LegacyRoleSettings](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| GET | `/rest/private/users/roles` | [LegacyAssignableRoles](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| GET | `/rest/private/roles/all` | [LegacyManagedRoles](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| GET | `/rest/private/roles/permissions` | [LegacyRolePermissions](../server-windows/internal/handlers/legacy_console_preferences.go) | Catalog and settings (flagged) |
| GET | `/storage/files/*filepath` | `ServeStoredFile` | Public |
| GET | `/api/windows/enroll` | `GetEnrollBootstrapScript` | Public |
| GET | `/rest/windows/enroll` | `GetEnrollBootstrapScript` | Public |
| GET | `/api/public/device-info/:deviceId` | `GetPublicDeviceInfo` | Public |
| GET | `/api/auth/sso-status` | `GetPublicSSOStatus` | Public |
| GET | `/rest/auth/sso-status` | `GetPublicSSOStatus` | Public |
| GET | `/api/auth/login/microsoft` | `StartMicrosoftOAuth` | Public |
| GET | `/rest/auth/login/microsoft` | `StartMicrosoftOAuth` | Public |
| GET | `/api/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Public |
| GET | `/rest/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Public |
| GET | `/api/windows/public/sso-status` | `GetPublicSSOStatus` | Public |
| GET | `/api/windows/public/auth/login/microsoft` | `StartMicrosoftOAuth` | Public |
| GET | `/api/windows/public/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Public |
| POST | `/api/windows/register` | `RegisterBootstrap` | Public |
| GET | `/storage/singularity-autopilot/singularity-agent.exe` | `DownloadAgentBinary` | Public Windows agent binary |
| GET | `/api/terminal/client` | `HandleAgentTerminal` | Windows agent WebSocket |
| GET | `/api/terminal/agent` | `HandleAgentTerminal` | Windows agent WebSocket |
| GET | `/api/taskmgr/agent` | `HandleAgentTaskManager` | Windows agent WebSocket |
| GET | `/api/filexplorer/agent` | `HandleAgentFileExplorer` | Windows agent WebSocket |
| GET | `/api/terminal/operator` | `HandleAdminTerminal` | Operator WebSocket |
| GET | `/api/terminal/admin` | `HandleAdminTerminal` | Operator WebSocket |
| GET | `/api/taskmgr/admin` | `HandleAdminTaskManager` | Operator WebSocket |
| GET | `/api/filexplorer/admin` | `HandleAdminFileExplorer` | Operator WebSocket |
| GET | `/rest/windows/health` | Health check | Public Windows |
| GET | `/rest/windows/downloads/:downloadToken` | `DownloadInstaller` | Public Windows |
| GET | `/rest/windows/public/sso-status` | `GetPublicSSOStatus` | Public Windows |
| GET | `/rest/windows/public/auth/login/microsoft` | `StartMicrosoftOAuth` | Public Windows |
| GET | `/rest/windows/public/auth/callback/microsoft` | `MicrosoftOAuthCallback` | Public Windows |
| POST | `/rest/windows/enroll` | `Enroll` | Enrollment and token renewal |
| POST | `/rest/windows/token/refresh` | `RefreshAgentToken` | Enrollment and token renewal |
| POST | `/rest/windows/checkin` | `Checkin` | Windows agent |
| POST | `/rest/windows/inventory` | `Inventory` | Windows agent |
| POST | `/rest/windows/uninstall` | `Uninstall` | Windows agent |
| GET | `/rest/windows/commands/poll` | `PollCommand` | Windows agent |
| POST | `/rest/windows/commands/:commandId/complete` | `CompleteCommand` | Windows agent |
| POST | `/rest/windows/commands/:commandId/result` | `SubmitCommandResult` | Windows agent |
| GET | `/rest/windows/devices/:hardwareId/configurations` | `GetDeviceConfigurations` | Windows agent |
| POST | `/rest/windows/devices/:hardwareId/policy-enforcement` | `ReportPolicyEnforcement` | Windows agent |
| POST | `/rest/windows/devices/:hardwareId/bitlocker-key` | `SubmitBitLockerKey` | Windows agent |
| POST | `/rest/windows/devices/:hardwareId/provisioning-complete` | `ReportProvisioningComplete` | Windows agent |
| POST | `/rest/windows/devices/:hardwareId/apps/status` | `ReportDeviceAppStatus` | Windows agent |
| POST | `/rest/windows/devices/:hardwareId/logs/app-install` | `ReportAppInstallLog` | Windows agent |
| POST | `/rest/windows/devices/:hardwareId/logs/file-deployment` | `ReportFileDeploymentLog` | Windows agent |
| GET | `/rest/windows/devices/:hardwareId/effective-config` | `GetDeviceEffectiveConfig` | Windows agent or console |
| GET | `/rest/windows/dashboard/summary` | `GetDashboardSummary` | Windows console |
| GET | `/rest/windows/dashboard/attention-devices` | `GetDashboardAttentionDevices` | Windows console |
| GET | `/rest/windows/dashboard/app-version-mismatches` | `GetDashboardAppVersionMismatches` | Windows console |
| GET | `/rest/windows/devices` | `ListDevices` | Windows console |
| GET | `/rest/windows/devices/:hardwareId` | `GetDevice` | Windows console |
| PATCH | `/rest/windows/devices/:hardwareId/group` | `UpdateDeviceGroupMembership` | Windows console |
| DELETE | `/rest/windows/devices/:hardwareId` | `DeleteDevice` | Windows console |
| POST | `/rest/windows/devices/:hardwareId/commands` | `EnqueueCommand` | Windows console |
| GET | `/rest/windows/devices/:hardwareId/commands/latest` | `GetLatestCommand` | Windows console |
| GET | `/rest/windows/devices/:hardwareId/logs` | `ListDeviceCommandLogs` | Windows console |
| GET | `/rest/windows/devices/:hardwareId/terminal` | `HandleAdminTerminal` | Windows console |
| GET | `/rest/windows/devices/:hardwareId/services` | `GetDeviceServices` | Windows console |
| POST | `/rest/windows/devices/:hardwareId/services/refresh` | `RefreshDeviceServices` | Windows console |
| POST | `/rest/windows/devices/:hardwareId/services/:serviceName/restart` | `RestartDeviceService` | Windows console |
| GET | `/rest/windows/enrollment-setup` | `GetEnrollmentSetup` | Windows console |
| GET | `/rest/windows/enrollment-provisioning` | `GetEnrollmentProvisioning` | Windows console |
| PUT | `/rest/windows/enrollment-provisioning` | `UpdateEnrollmentProvisioning` | Windows console |
| GET | `/rest/windows/enrollment-security` | `GetEnrollmentSecurity` | Windows console |
| PUT | `/rest/windows/enrollment-security` | `UpdateEnrollmentSecurity` | Windows console |
| GET | `/rest/windows/autopilot-agent` | `GetAutopilotAgent` | Windows console |
| POST | `/rest/windows/autopilot-agent/upload` | `UploadAutopilotAgent` | Windows console |
| POST | `/rest/windows/enrollment-token` | `CreateEnrollmentToken` | Windows console |
| GET | `/rest/windows/installers/default` | `GetDefaultInstaller` | Windows console |
| POST | `/rest/windows/installers/default` | `RegisterDefaultInstaller` | Windows console |
| POST | `/rest/windows/installers/link` | `LinkInstaller` | Windows console |
| GET | `/rest/windows/configurations` | `ListConfigProfiles` | Windows console |
| POST | `/rest/windows/configurations` | `CreateConfigProfile` | Windows console |
| GET | `/rest/windows/configurations/:id` | `GetConfigProfile` | Windows console |
| PUT | `/rest/windows/configurations/:id` | `UpdateConfigProfile` | Windows console |
| DELETE | `/rest/windows/configurations/:id` | `DeleteConfigProfile` | Windows console |
| GET | `/rest/windows/configurations/:id/assignments` | `GetConfigProfileAssignments` | Windows console |
| POST | `/rest/windows/configurations/:id/assign` | `AssignConfigProfile` | Windows console |
| GET | `/rest/windows/configurations/:id/apps` | `GetConfigProfileApps` | Windows console |
| POST | `/rest/windows/configurations/:id/apps` | `AssignConfigProfileApps` | Windows console |
| GET | `/rest/windows/configurations/:id/policies` | `GetConfigProfilePolicies` | Windows console |
| PUT | `/rest/windows/configurations/:id/policies` | `ReplaceConfigProfilePolicies` | Windows console |
| GET | `/rest/windows/configurations/:id/file-deployments` | `GetConfigProfileFileDeployments` | Windows console |
| POST | `/rest/windows/configurations/:id/file-deployments` | `AssignConfigProfileFileDeployments` | Windows console |
| GET | `/rest/windows/files` | `ListStoredFiles` | Windows console |
| POST | `/rest/windows/files/upload` | `UploadStoredFile` | Windows console |
| DELETE | `/rest/windows/files/:id` | `DeleteStoredFile` | Windows console |
| GET | `/rest/windows/scripts` | `ListPowerShellScripts` | Windows console |
| POST | `/rest/windows/scripts` | `CreatePowerShellScript` | Windows console |
| GET | `/rest/windows/scripts/:id` | `GetPowerShellScript` | Windows console |
| PUT | `/rest/windows/scripts/:id` | `UpdatePowerShellScript` | Windows console |
| DELETE | `/rest/windows/scripts/:id` | `DeletePowerShellScript` | Windows console |
| GET | `/rest/windows/apps` | `ListSoftwareApps` | Windows console |
| POST | `/rest/windows/applications/upload` | `UploadApplication` | Windows console |
| POST | `/rest/windows/apps` | `CreateSoftwareApp` | Windows console |
| GET | `/rest/windows/apps/:id` | `GetSoftwareApp` | Windows console |
| PUT | `/rest/windows/apps/:id` | `UpdateSoftwareApp` | Windows console |
| POST | `/rest/windows/apps/:id/versions` | `CreateApplicationVersion` | Windows console |
| PUT | `/rest/windows/apps/:id/versions/:versionId` | `UpdateApplicationVersion` | Windows console |
| DELETE | `/rest/windows/apps/:id/versions/:versionId` | `DeleteApplicationVersion` | Windows console |
| DELETE | `/rest/windows/apps/:id` | `DeleteSoftwareApp` | Windows console |
| GET | `/rest/windows/devices/:hardwareId/apps/status` | `GetDeviceAppStatuses` | Windows console |
| POST | `/rest/windows/devices/:hardwareId/apps/:appId/assign` | `AssignDeviceApp` | Windows console |
| DELETE | `/rest/windows/devices/:hardwareId/apps/:appId/assign` | `UnassignDeviceApp` | Windows console |
| POST | `/rest/windows/devices/:hardwareId/apps/:appId/retry` | `RetryDeviceApp` | Windows console |
| GET | `/rest/windows/groups` | `ListDeviceGroups` | Windows console |
| GET | `/rest/windows/groups/:id` | `GetDeviceGroup` | Windows console |
| POST | `/rest/windows/groups` | `CreateDeviceGroup` | Windows console |
| PUT | `/rest/windows/groups/:id` | `UpdateDeviceGroup` | Windows console |
| DELETE | `/rest/windows/groups/:id` | `DeleteDeviceGroup` | Windows console |
| GET | `/rest/windows/roles` | `ListRoleMatrix` | Windows console |
| PUT | `/rest/windows/roles/:roleId` | `UpdateRoleMatrix` | Windows console |
| GET | `/rest/windows/console/roles` | `ListConsoleRoles` | Windows console |
| GET | `/rest/windows/console/role-permissions` | `ListConsoleRolePermissions` | Windows console |
| GET | `/rest/windows/console/users` | `ListConsoleUsers` | Windows console |
| GET | `/rest/windows/console/user-roles` | `ListConsoleUserRoles` | Windows console |
| PUT | `/rest/windows/console/users` | `UpsertConsoleUser` | Windows console |
| DELETE | `/rest/windows/console/users/:userId` | `DeleteConsoleUser` | Windows console |
| GET | `/rest/windows/console/settings` | `GetConsoleSettings` | Windows console |
| POST | `/rest/windows/android/devices/search` | `SearchAndroidDevices` | Windows console |
| GET | `/rest/windows/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Windows console |
| GET | `/rest/windows/me` | `GetConsoleProfile` | Windows console |
| GET | `/rest/windows/sso-settings` | `GetSSOSettings` | Windows console |
| PUT | `/rest/windows/sso-settings` | `UpdateSSOSettings` | Windows console |
| GET | `/rest/sso/settings` | `GetSSOSettings` | Console SSO |
| PUT | `/rest/sso/settings` | `UpdateSSOSettings` | Console SSO |
| GET | `/api/sso/settings` | `GetSSOSettings` | Console SSO |
| PUT | `/api/sso/settings` | `UpdateSSOSettings` | Console SSO |
| GET | `/api/windows/roles` | `ListRoleMatrix` | Windows console |
| PUT | `/api/windows/roles/:roleId` | `UpdateRoleMatrix` | Windows console |
| GET | `/api/windows/console/roles` | `ListConsoleRoles` | Windows console |
| GET | `/api/windows/console/role-permissions` | `ListConsoleRolePermissions` | Windows console |
| GET | `/api/windows/console/users` | `ListConsoleUsers` | Windows console |
| GET | `/api/windows/console/user-roles` | `ListConsoleUserRoles` | Windows console |
| PUT | `/api/windows/console/users` | `UpsertConsoleUser` | Windows console |
| DELETE | `/api/windows/console/users/:userId` | `DeleteConsoleUser` | Windows console |
| GET | `/api/windows/console/settings` | `GetConsoleSettings` | Windows console |
| POST | `/api/windows/android/devices/search` | `SearchAndroidDevices` | Windows console |
| GET | `/api/windows/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Windows console |
| GET | `/api/windows/me` | `GetConsoleProfile` | Windows console |
| GET | `/api/windows/sso-settings` | `GetSSOSettings` | Windows console |
| PUT | `/api/windows/sso-settings` | `UpdateSSOSettings` | Windows console |
| POST | `/rest/android/devices/search` | `SearchAndroidDevices` | Android console |
| GET | `/rest/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Android console |
| POST | `/api/android/devices/search` | `SearchAndroidDevices` | Android console |
| GET | `/api/android/devices/number/:number` | `GetAndroidDeviceByNumber` | Android console |
| PUT | `/rest/private/applications/validatePkg` | `LegacyValidateApplication` | Console and plugins (flagged) |
| POST | `/rest/plugins/audit/private/log/search` | `LegacyAuditSearch` | Console and plugins (flagged) |
| GET | `/rest/private/customers/{id}/edit` | `LegacyCustomerDetails` | Console and plugins (flagged) |
| GET | `/rest/private/customers/search` | `LegacyCustomerSearch` | Console and plugins (flagged) |
| POST | `/rest/private/customers/search` | `LegacyCustomerSearch` | Console and plugins (flagged) |
| GET | `/rest/private/customers/search/{value}` | `LegacyCustomerSearch` | Console and plugins (flagged) |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/{deviceNumber}` | `LegacyDeviceInfoDetails` | Console and plugins (flagged) |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/export` | `LegacyDeviceInfoHistory` | Console and plugins (flagged) |
| GET | `/rest/plugins/deviceinfo/deviceinfo/private/search/device` | `LegacyDeviceInfoLookup` | Console and plugins (flagged) |
| POST | `/rest/plugins/deviceinfo/deviceinfo/private/search/dynamic` | `LegacyDeviceInfoHistory` | Console and plugins (flagged) |
| GET | `/rest/plugins/deviceinventory/private/{deviceNumber}` | `LegacyDeviceInventory` | Console and plugins (flagged) |
| POST | `/rest/plugins/deviceinventory/public/upload` | `LegacyUploadDeviceInventory` | Console and plugins (flagged) |
| GET | `/rest/plugins/devicelocation/private/{deviceNumber}` | `LegacyDeviceLocation` | Console and plugins (flagged) |
| GET | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `LegacyDeviceLogSettings` | Console and plugins (flagged) |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private` | `LegacySaveDeviceLogSettings` | Console and plugins (flagged) |
| POST | `/rest/plugins/devicelog/log/private/search` | `LegacyDeviceLogSearch` | Console and plugins (flagged) |
| POST | `/rest/plugins/devicelog/log/private/search/export` | `LegacyDeviceLogSearch` | Console and plugins (flagged) |
| GET | `/rest/private/devices/{id}/applicationSettings` | `LegacyDeviceApplicationSettings` | Console and plugins (flagged) |
| POST | `/rest/private/devices/{id}/applicationSettings` | `LegacySaveDeviceApplicationSettings` | Console and plugins (flagged) |
| POST | `/rest/private/devices/{id}/description` | `LegacySaveDeviceDescription` | Console and plugins (flagged) |
| GET | `/rest/private/web-ui-files/apps/{url}` | `LegacyFileApplications` | Console and plugins (flagged) |
| GET | `/rest/private/web-ui-files/configurations/{id}` | `LegacyFileConfigurations` | Console and plugins (flagged) |
| GET | `/rest/private/web-ui-files/limit` | `LegacyConsoleFiles.Limit` | Console and plugins (flagged) |
| GET | `/rest/private/web-ui-files/search` | `LegacyConsoleFiles.Search` | Console and plugins (flagged) |
| GET | `/rest/private/web-ui-files/search/{value}` | `LegacyConsoleFiles.Search` | Console and plugins (flagged) |
| PUT | `/rest/private/groups` | `LegacySaveGroup` | Console and plugins (flagged) |
| DELETE | `/rest/private/groups/{id}` | `LegacyRemoveGroup` | Console and plugins (flagged) |
| PUT | `/rest/private/icons` | `LegacySaveIcon` | Console and plugins (flagged) |
| DELETE | `/rest/private/icons/{id}` | `LegacyRemoveIcon` | Console and plugins (flagged) |
| DELETE | `/rest/plugins/messaging/{id}` | `LegacyDeletePluginHistory` | Console and plugins (flagged) |
| GET | `/rest/plugins/messaging/private/purge/{days}` | `LegacyDeletePluginHistory` | Console and plugins (flagged) |
| POST | `/rest/plugins/messaging/private/search` | `LegacySearchMessages` | Console and plugins (flagged) |
| GET | `/rest/plugin/main/private/active` | `LegacyConsolePlugins` | Console and plugins (flagged) |
| GET | `/rest/plugin/main/private/available` | `LegacyConsolePlugins` | Console and plugins (flagged) |
| POST | `/rest/plugin/main/private/disabled` | `LegacyDisableConsolePlugins` | Console and plugins (flagged) |
| GET | `/rest/plugin/main/public/registered` | `LegacyRegisteredPlugins` | Console and plugins (flagged) |
| DELETE | `/rest/plugins/push/private/{id}` | `LegacyDeletePluginHistory` | Console and plugins (flagged) |
| GET | `/rest/plugins/push/private/purge/{days}` | `LegacyDeletePluginHistory` | Console and plugins (flagged) |
| POST | `/rest/plugins/push/private/search` | `LegacySearchMessages` | Console and plugins (flagged) |
| POST | `/rest/plugins/push/private/searchTasks` | `LegacySearchPushTasks` | Console and plugins (flagged) |
| PUT | `/rest/plugins/push/private/task` | `LegacySavePushTask` | Console and plugins (flagged) |
| DELETE | `/rest/plugins/push/private/task/{id}` | `LegacyDeletePluginHistory` | Console and plugins (flagged) |
| GET | `/rest/private/settings` | `LegacyConsoleSettings` | Console and plugins (flagged) |
| POST | `/rest/private/settings/design` | `LegacySaveDesignSettings` | Console and plugins (flagged) |
| POST | `/rest/private/settings/lang` | `LegacySaveLanguageSettings` | Console and plugins (flagged) |
| POST | `/rest/private/settings/misc` | `LegacySaveMiscSettings` | Console and plugins (flagged) |
| POST | `/rest/private/settings/userRoles/common` | `LegacySaveRoleSettings` | Console and plugins (flagged) |
| GET | `/rest/private/users/{id}` | `LegacyConsoleUserDetails` | Console and plugins (flagged) |
| GET | `/rest/private/users/all` | `LegacyConsoleUsers` | Console and plugins (flagged) |
| GET | `/rest/private/users/superadmin/all/{customerId}` | `LegacyConsoleUsers` | Console and plugins (flagged) |
| DELETE | `/rest/private/applications/{id}` | `LegacyFileWrites.DeleteApplication` | Commands, configurations and files (flagged) |
| POST | `/rest/private/applications/configurations` | `LegacyAndroidCommands.SaveApplicationLinks` | Commands, configurations and files (flagged) |
| POST | `/rest/private/applications/version/configurations` | `LegacyAndroidCommands.SaveApplicationLinks` | Commands, configurations and files (flagged) |
| DELETE | `/rest/private/applications/versions/{id}` | `LegacyFileWrites.DeleteApplication` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/applications/web` | `LegacySaveWebApplication` | Commands, configurations and files (flagged) |
| POST | `/rest/private/config-files` | `LegacyFileWrites.DirectUpload` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/configurations` | `LegacyAndroidCommands.SaveConfiguration` | Commands, configurations and files (flagged) |
| DELETE | `/rest/private/configurations/{id}` | `LegacyDeleteConfiguration` | Commands, configurations and files (flagged) |
| GET | `/rest/private/configurations/{id}` | `LegacyConfigurationDetails` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/configurations/application/upgrade` | `LegacyUpgradeConfiguration` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/configurations/copy` | `LegacyCopyConfiguration` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private` | `LegacyAndroidCommands.SaveDeviceInfoSettings` | Commands, configurations and files (flagged) |
| POST | `/rest/plugins/deviceinventory/private/scan` | `LegacyAndroidCommands.InventoryScan` | Commands, configurations and files (flagged) |
| GET | `/rest/plugins/deviceinventory/private/scan/{deviceNumber}` | `LegacyAndroidCommands.InventoryScan` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule` | `LegacyAndroidCommands.SaveLogRule` | Commands, configurations and files (flagged) |
| DELETE | `/rest/plugins/devicelog/devicelog-plugin-settings/private/rule/{id}` | `LegacyAndroidCommands.DeleteLogRule` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/deviceremote/private/start` | `LegacyAndroidCommands.Remote` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/deviceremote/private/stop` | `LegacyAndroidCommands.Remote` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/devicereset/private/lock` | `LegacyAndroidCommands.Reset` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/devicereset/private/password` | `LegacyAndroidCommands.Reset` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/devicereset/private/reboot` | `LegacyAndroidCommands.Reset` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/devicereset/private/reset` | `LegacyAndroidCommands.Reset` | Commands, configurations and files (flagged) |
| PUT | `/rest/plugins/devicereset/private/unlock` | `LegacyAndroidCommands.Reset` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/devices` | `LegacyAndroidCommands.SaveDevice` | Commands, configurations and files (flagged) |
| DELETE | `/rest/private/devices/{id}` | `LegacyRemoveDevices` | Commands, configurations and files (flagged) |
| POST | `/rest/private/devices/{id}/applicationSettings/notify` | `LegacyAndroidCommands.NotifyApplicationSettings` | Commands, configurations and files (flagged) |
| POST | `/rest/private/devices/deleteBulk` | `LegacyRemoveDevices` | Commands, configurations and files (flagged) |
| POST | `/rest/private/devices/groupBulk` | `LegacyDeviceGroupBulk` | Commands, configurations and files (flagged) |
| GET | `/rest/private/devices/number/{number}` | `LegacyDeviceByNumber` | Commands, configurations and files (flagged) |
| POST | `/rest/private/devices/search` | `LegacySearchDevices` | Commands, configurations and files (flagged) |
| GET | `/rest/private/web-ui-files/{filePath}` | `LegacyFileWrites.Download` | Commands, configurations and files (flagged) |
| POST | `/rest/private/web-ui-files/configurations` | `LegacyAndroidCommands.SaveFileConfigurations` | Commands, configurations and files (flagged) |
| POST | `/rest/private/web-ui-files/raw` | `LegacyFileWrites.UploadRaw` | Commands, configurations and files (flagged) |
| POST | `/rest/private/web-ui-files/remove` | `LegacyFileWrites.Remove` | Commands, configurations and files (flagged) |
| POST | `/rest/private/web-ui-files/update` | `LegacyFileWrites.Update` | Commands, configurations and files (flagged) |
| POST | `/rest/private/icon-files` | `LegacyFileWrites.DirectUpload` | Commands, configurations and files (flagged) |
| POST | `/rest/plugins/messaging/private/send` | `LegacyAndroidCommands.Send` | Commands, configurations and files (flagged) |
| POST | `/rest/private/push` | `LegacyAndroidCommands.Send` | Commands, configurations and files (flagged) |
| POST | `/rest/plugins/push/private/send` | `LegacyAndroidCommands.Send` | Commands, configurations and files (flagged) |
| GET | `/rest/public/qr/{id}` | `LegacyProvisioning.QR` | Commands, configurations and files (flagged) |
| GET | `/rest/public/qr/json/{id}` | `LegacyProvisioning.QR` | Commands, configurations and files (flagged) |
| PUT | `/rest/public/stats` | `LegacySaveUsageStats` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/users` | `LegacySaveUser` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/users/details` | `LegacySaveUserDetails` | Commands, configurations and files (flagged) |
| DELETE | `/rest/private/users/other/{id}` | `LegacyDeleteUser` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/users/superadmin/password` | `LegacySuperAdminPassword` | Commands, configurations and files (flagged) |
| PUT | `/rest/private/roles` | `LegacySaveRole` | Commands, configurations and files (flagged) |
| DELETE | `/rest/private/roles/{id}` | `LegacyDeleteRole` | Commands, configurations and files (flagged) |
| POST | `/rest/videos` | `LegacyVideos.Upload` | Commands, configurations and files (flagged) |
| GET | `/rest/videos/{fileName}` | `LegacyVideos.Download` | Commands, configurations and files (flagged) |
| GET | `/rest/swagger.json` | `legacySwagger` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/swagger.yaml` | `legacySwagger` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/private/applications/admin/common/{id}` | `LegacyFileWrites.MakeApplicationCommon` | `GO_LEGACY_FINAL_ENABLED` |
| PUT | `/rest/private/applications/android` | `LegacyFileWrites.SaveAndroidApplication` | `GO_LEGACY_FINAL_ENABLED` |
| PUT | `/rest/private/applications/versions` | `LegacyFileWrites.SaveAndroidVersion` | `GO_LEGACY_FINAL_ENABLED` |
| POST | `/rest/public/auth/login` | `LegacySessions.Login` | `GO_LEGACY_FINAL_ENABLED` |
| POST | `/rest/public/auth/logout` | `LegacySessions.Logout` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/public/auth/options` | `LegacySessions.Options` | `GO_LEGACY_FINAL_ENABLED` |
| PUT | `/rest/private/customers` | `LegacyCustomerWrites.Save` | `GO_LEGACY_FINAL_ENABLED` |
| DELETE | `/rest/private/customers/{id}` | `LegacyCustomerWrites.Delete` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/private/customers/impersonate/{id}` | `LegacySessions.Impersonate` | `GO_LEGACY_FINAL_ENABLED` |
| POST | `/rest/private/web-ui-files` | `LegacyFileWrites.UploadApplication` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/plugins/messaging/public/status/{id}/{status}` | `LegacyMessageReceipt` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/public/passwordReset/canRecover` | `LegacyAccountRecovery.CanRecover` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/public/passwordReset/recover/{username}` | `LegacyAccountRecovery.Recover` | `GO_LEGACY_FINAL_ENABLED` |
| POST | `/rest/public/passwordReset/reset` | `LegacyAccountRecovery.ResetPassword` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/public/passwordReset/settings/{token}` | `LegacyAccountRecovery.ResetSettings` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/public/files/{filePath}` | `410 Gone` | `GO_LEGACY_FINAL_ENABLED` · Retired, use `/files/*` |
| POST | `/rest/public/applications/upload` | `LegacyFileWrites.DeviceApplicationUpload` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/public/signup/canSignup` | `LegacyAccountRecovery.CanSignup` | `GO_LEGACY_FINAL_ENABLED` |
| POST | `/rest/public/signup/complete` | `LegacyAccountRecovery.Complete` | `GO_LEGACY_FINAL_ENABLED` |
| POST | `/rest/public/signup/verifyEmail` | `LegacyAccountRecovery.VerifyEmail` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/public/signup/verifyToken/{token}` | `LegacyAccountRecovery.VerifyToken` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/private/summary/devices` | `LegacyDeviceSummary` | `GO_LEGACY_FINAL_ENABLED` |
| POST | `/rest/private/update` | `LegacyUpdates.Apply` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/private/update/check` | `LegacyUpdates.Check` | `GO_LEGACY_FINAL_ENABLED` |
| GET | `/rest/private/users/impersonate/{id}` | `LegacySessions.Impersonate` | `GO_LEGACY_FINAL_ENABLED` |
