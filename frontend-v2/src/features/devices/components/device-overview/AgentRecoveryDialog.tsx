import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { OverviewCopyButton } from './OverviewCopyButton'
import { issueWindowsAgentRecovery } from '@/features/windows/api/windows-api'

const recoveryScript = `$key = 'HKLM:\\SOFTWARE\\Singularity MDM\\Agent'
$token = Read-Host 'Recovery invitation' -AsSecureString
$value = [System.Management.Automation.PSCredential]::new('recovery', $token).GetNetworkCredential().Password
try {
    Set-ItemProperty -LiteralPath $key -Name EnrollmentToken -Value $value -ErrorAction Stop
    Restart-Service -Name SingularityMDMAgent -ErrorAction Stop
} finally {
    Remove-Variable value, token
}`

export function AgentRecoveryDialog({ hardwareId, onClose }: { hardwareId: string; onClose: () => void }) {
  const [invitation, setInvitation] = useState<{ token: string; expiresAt: string }>()
  const [pending, setPending] = useState(false)
  const [failed, setFailed] = useState(false)

  async function issue() {
    setPending(true)
    setFailed(false)
    try {
      setInvitation(await issueWindowsAgentRecovery(hardwareId))
    } catch {
      setFailed(true)
    } finally {
      setPending(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose() }}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-y-auto wrap-anywhere sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Recover agent token</DialogTitle>
          <DialogDescription>
            Issue a 30-minute, one-time invitation for this Windows device. Redeeming it replaces the previous agent token and preserves the device record and assignments.
          </DialogDescription>
        </DialogHeader>
        {invitation && (
          <div className="space-y-3 text-sm">
            <div className="flex items-center gap-2">
              <code className="min-w-0 flex-1 select-all break-all">{invitation.token}</code>
              <OverviewCopyButton value={invitation.token} />
            </div>
            <p>Expires {new Date(invitation.expiresAt).toLocaleString()}.</p>
            <p>On this PC, run the script in an elevated PowerShell window and paste the invitation when prompted. Use this for an agent whose local token is missing.</p>
            <div className="flex items-start gap-2">
              <pre className="min-w-0 flex-1 overflow-x-auto rounded bg-muted p-2 text-xs">{recoveryScript}</pre>
              <OverviewCopyButton value={recoveryScript} />
            </div>
            <p>After the device checks in, remove the temporary EnrollmentToken registry value.</p>
          </div>
        )}
        {failed && <p role="alert" className="text-sm text-destructive">Could not issue a recovery invitation.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>Close</Button>
          {!invitation && <Button disabled={pending} onClick={() => void issue()}>Issue invitation</Button>}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
