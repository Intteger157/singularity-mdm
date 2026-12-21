export const androidDeviceColumns = [
  'date', 'model', 'permissions', 'installations', 'files', 'configuration', 'battery', 'androidVersion', 'publicIp',
] as const

export type AndroidDeviceColumn = (typeof androidDeviceColumns)[number]

export function loadHiddenAndroidColumns(key: string): AndroidDeviceColumn[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
    return Array.isArray(stored) ? androidDeviceColumns.filter((column) => stored.includes(column)) : []
  } catch {
    return []
  }
}

export function saveHiddenAndroidColumns(key: string, columns: AndroidDeviceColumn[]): void {
  try {
    localStorage.setItem(key, JSON.stringify(columns))
  } catch {
    // The table still uses the selected columns when browser storage is unavailable.
  }
}
