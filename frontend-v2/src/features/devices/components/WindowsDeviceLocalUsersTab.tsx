import { DeviceTableSearch } from '@/features/devices/components/DeviceTableSearch'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Settings2 } from 'lucide-react'
import { toast } from 'sonner'
import type { LocalUser } from '@/shared/api/types/device-detail'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Autocomplete } from '@base-ui/react/autocomplete'
import { FlatSelect, selectOptionClass, selectPopupClass } from '@/components/ui/flat-select'
import { OVERVIEW_FLAT_CARD_CLASS } from '@/features/devices/components/overview-card-styles'
import { useDeviceDetailCommandToast } from '@/features/devices/context/device-detail-command-toast-context'
import { useWindowsDeviceCommandMutation } from '@/features/windows/hooks/use-windows-device-command'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { cn } from '@/lib/utils'

const SUGGESTED_GROUPS = ['Administrators', 'Remote Desktop Users', 'Users', 'Power Users'] as const

type GroupMembershipAction = 'add' | 'remove'

interface WindowsDeviceLocalUsersTabProps {
  hardwareId: string
  localUsers: LocalUser[]
}

export function WindowsDeviceLocalUsersTab({
  hardwareId,
  localUsers,
}: WindowsDeviceLocalUsersTabProps) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const { canMutate } = usePermissions()
  const commandMutation = useWindowsDeviceCommandMutation(hardwareId)
  const { trackActionLogCommand } = useDeviceDetailCommandToast()

  const [selectedUser, setSelectedUser] = useState<LocalUser | null>(null)
  const [groupAction, setGroupAction] = useState<GroupMembershipAction>('add')
  const [groupName, setGroupName] = useState('Administrators')

  const search = query.trim().toLowerCase()
  const visible = localUsers.filter((item) =>
    !search || [item.username].some((value) => value?.toLowerCase().includes(search)),
  )
  const handleOpenManage = (user: LocalUser) => {
    setSelectedUser(user)
    setGroupAction('add')
    setGroupName('Administrators')
  }

  const handleDialogOpenChange = (open: boolean) => {
    if (!open) {
      setSelectedUser(null)
    }
  }

  const handleSubmit = async () => {
    if (!selectedUser) {
      return
    }

    const group = groupName.trim()
    if (!group) {
      toast.error(t('deviceDetail.users.manageGroups.groupRequired'))
      return
    }

    try {
      const response = await commandMutation.mutateAsync({
        action: 'manage_local_group',
        payload: {
          username: selectedUser.username,
          group,
          action: groupAction,
        },
      })
      if (response.logId) {
        trackActionLogCommand(hardwareId, response.logId)
      }
      toast.success(t('deviceDetail.users.manageGroups.commandQueued'))
      handleDialogOpenChange(false)
    } catch {
      toast.error(t('deviceDetail.users.manageGroups.commandError'))
    }
  }

  return (
    <>
      <Card className={cn('w-full overflow-hidden py-0', OVERVIEW_FLAT_CARD_CLASS)}>
        <CardContent className="editor-table p-0">
          <DeviceTableSearch
            query={query} onChange={setQuery}
            placeholder={t('deviceDetail.users.search')} count={visible.length}
          />
          <table className="w-full text-left text-sm">
            <thead className="border-b bg-muted/40 text-muted-foreground">
              <tr>
                <th className="px-4 py-2.5 font-medium">{t('deviceDetail.users.username')}</th>
                <th className="px-4 py-2.5 font-medium">{t('deviceDetail.users.admin')}</th>
                <th className="px-4 py-2.5 font-medium">{t('deviceDetail.users.status')}</th>
                {canMutate && (
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.users.actions')}</th>
                )}
              </tr>
            </thead>
            <tbody>
              {visible.map((user) => (
                <tr key={user.username} className="border-b last:border-0">
                  <td data-label={t('deviceDetail.users.username')} className="px-4 py-2.5 font-mono text-xs">{user.username}</td>
                  <td data-label={t('deviceDetail.users.admin')} className="px-4 py-2.5">
                    {user.isAdmin ? t('deviceDetail.users.yes') : t('deviceDetail.users.no')}
                  </td>
                  <td data-label={t('deviceDetail.users.status')} className="px-4 py-2.5">
                    <Badge
                      variant={
                        user.status === 'active'
                          ? 'default'
                          : user.status === 'locked'
                            ? 'destructive'
                            : 'secondary'
                      }
                    >
                      {user.status}
                    </Badge>
                  </td>
                  {canMutate && (
                    <td data-label={t('deviceDetail.users.actions')} className="px-4 py-2.5">
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled={commandMutation.isPending}
                        onClick={() => handleOpenManage(user)}
                      >
                        <Settings2 className="size-3.5" />
                        {t('deviceDetail.users.manageGroups.manage')}
                      </Button>
                    </td>
                  )}
                </tr>
              ))}
              {visible.length === 0 && (
                <tr>
                  <td
                    colSpan={canMutate ? 4 : 3}
                    className="px-4 py-8 text-center text-muted-foreground"
                  >
                    {t(search ? 'common.list.noMatches' : 'deviceDetail.users.empty')}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </CardContent>
      </Card>

      <Dialog open={selectedUser != null} onOpenChange={handleDialogOpenChange}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-y-auto wrap-anywhere sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {t('deviceDetail.users.manageGroups.title', { username: selectedUser?.username ?? '' })}
            </DialogTitle>
            <DialogDescription>{t('deviceDetail.users.manageGroups.description')}</DialogDescription>
          </DialogHeader>

          <div className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="local-group-action">{t('deviceDetail.users.manageGroups.action')}</Label>
              <FlatSelect
                id="local-group-action"
                value={groupAction}
                onChange={(value) => setGroupAction(value as GroupMembershipAction)}
                options={[
                  { value: 'add', label: t('deviceDetail.users.manageGroups.actionAdd') },
                  { value: 'remove', label: t('deviceDetail.users.manageGroups.actionRemove') },
                ]}
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="local-group-name">{t('deviceDetail.users.manageGroups.groupName')}</Label>
              <Autocomplete.Root items={SUGGESTED_GROUPS} value={groupName} onValueChange={setGroupName}>
                <Autocomplete.Input
                  id="local-group-name"
                  render={<Input />}
                  placeholder={t('deviceDetail.users.manageGroups.groupPlaceholder')}
                />
                <Autocomplete.Portal>
                  <Autocomplete.Positioner sideOffset={4} className="z-50">
                    <Autocomplete.Popup className={`${selectPopupClass} data-empty:hidden`}>
                      <Autocomplete.List>
                        {(group: string) => (
                          <Autocomplete.Item key={group} value={group} className={selectOptionClass}>
                            {group}
                          </Autocomplete.Item>
                        )}
                      </Autocomplete.List>
                    </Autocomplete.Popup>
                  </Autocomplete.Positioner>
                </Autocomplete.Portal>
              </Autocomplete.Root>
            </div>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => handleDialogOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="button" disabled={!groupName.trim() || commandMutation.isPending} onClick={() => void handleSubmit()}>
              {t('deviceDetail.users.manageGroups.sendCommand')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
