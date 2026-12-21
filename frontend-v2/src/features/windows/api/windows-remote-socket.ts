import { WINDOWS_API_BASE } from '@/shared/api/config'
import { createWindowsRemoteTicket } from '@/features/windows/api/windows-api'

type RemoteSessionKind = 'terminal' | 'taskmgr' | 'filexplorer'

export async function buildWindowsRemoteSocketUrl(
  kind: RemoteSessionKind,
  hardwareId: string,
  signal: AbortSignal,
): Promise<string> {
  const ticket = await createWindowsRemoteTicket(kind, hardwareId, signal)
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const path = kind === 'terminal'
    ? `${WINDOWS_API_BASE}/devices/${encodeURIComponent(hardwareId)}/terminal`
    : `/api/${kind}/admin`
  const url = new URL(`${protocol}//${window.location.host}${path}`)
  if (kind !== 'terminal') url.searchParams.set('deviceID', hardwareId)
  url.searchParams.set('ticket', ticket)
  return url.toString()
}
