import type { DeviceCommandLogEntry } from '@/features/windows/api/windows-api'
import type { InstalledSoftware } from '@/shared/api/types/device-detail'

function uninstallKey(name: string, command: string, version: string) {
  return JSON.stringify([name.trim().toLowerCase(), command.trim(), version])
}

// Completed commands describe past installations, even when the version is unchanged.
export function getPendingUninstalls(logs: DeviceCommandLogEntry[]) {
  const pending = new Set<string>()
  for (const log of logs) {
    if (log.status !== 'Pending') continue
    if (log.commandName !== 'UninstallApp' && log.commandName !== 'UninstallAppWithSHA256') continue
    try {
      const { appName, appVersion = '', uninstallString } = JSON.parse(log.payload)
      if (typeof appName !== 'string' || typeof appVersion !== 'string' || typeof uninstallString !== 'string') continue
      if (!appName.trim() || !uninstallString.trim()) continue
      pending.add(uninstallKey(appName, uninstallString, appVersion))
    } catch {
      continue
    }
  }

  return (app: InstalledSoftware) => {
    const command = app.uninstallString
    if (!command) return false
    // The Windows agent treats a missing version as a match for any version.
    return pending.has(uninstallKey(app.name, command, app.version)) ||
      pending.has(uninstallKey(app.name, command, ''))
  }
}
