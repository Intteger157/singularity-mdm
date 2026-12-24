import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { RolePermission } from '@/features/roles/api/roles-api'
import {
  ACCESS_LEVEL_OPTIONS,
  DEFAULT_ACCESS_LEVEL,
  DEFAULT_PLATFORM_SCOPE,
  PLATFORM_SCOPES,
  type AccessLevel,
  type PlatformScope,
} from '@/features/roles/api/role-matrix-api'
import { RoleMatrixNotPersistedError, type RoleWithMatrix } from '@/features/roles/lib/role-matrix'
import { useRolePermissionsQuery, useUpsertRoleMutation } from '@/features/roles/hooks/use-roles'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { ManagementSearch } from '@/shared/components/ManagementSearch'
import { FlatSelect } from '@/components/ui/flat-select'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { toast } from 'sonner'

interface RoleFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  matrixUnavailable: boolean
  role?: RoleWithMatrix | null
  onSaved?: () => void
}

export function RoleFormDialog({ open, onOpenChange, role, onSaved, matrixUnavailable }: RoleFormDialogProps) {
  const { t } = useTranslation()
  const permissionsQuery = useRolePermissionsQuery()
  const upsertMutation = useUpsertRoleMutation()

  const [filter, setFilter] = useState('')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [platformScope, setPlatformScope] = useState<PlatformScope>(DEFAULT_PLATFORM_SCOPE)
  const [accessLevel, setAccessLevel] = useState<AccessLevel>(DEFAULT_ACCESS_LEVEL)
  const [selectedPermissionIds, setSelectedPermissionIds] = useState<number[]>([])

  useEffect(() => {
    if (!open) return
    setFilter('')
    setName(role?.name ?? '')
    setDescription(role?.description ?? '')
    setPlatformScope(role?.platformScope ?? DEFAULT_PLATFORM_SCOPE)
    setAccessLevel(role?.accessLevel ?? DEFAULT_ACCESS_LEVEL)
    setSelectedPermissionIds((role?.permissions ?? []).map((p) => p.id))
  }, [open, role])

  const platformScopeOptions = useMemo(
    () => PLATFORM_SCOPES.map((scope) => ({ value: scope, label: t(`roles.scope.${scope}`) })),
    [t],
  )

  const accessLevelOptions = useMemo(
    () => ACCESS_LEVEL_OPTIONS.map((level) => ({ value: level, label: t(`roles.level.${level}`) })),
    [t],
  )

  const togglePermission = (permission: RolePermission) => {
    setSelectedPermissionIds((prev) =>
      prev.includes(permission.id)
        ? prev.filter((id) => id !== permission.id)
        : [...prev, permission.id]
    )
  }

  const unavailable = permissionsQuery.isPending || permissionsQuery.isError || matrixUnavailable
  const handleSave = async () => {
    if (unavailable) return
    if (!name.trim()) {
      toast.error(t('roles.form.nameRequired'))
      return
    }

    try {
      await upsertMutation.mutateAsync({
        id: role?.id,
        name: name.trim(),
        description: description.trim() || undefined,
        platformScope,
        accessLevel,
        permissions: selectedPermissionIds.map((id) => ({ id, name: '' })),
      })
      toast.success(t('roles.form.saved'))
      onSaved?.()
      onOpenChange(false)
    } catch (error) {
      // The role and its matrix are written by two separate backends, so a
      // partial save has to be reported differently from an outright failure.
      if (error instanceof RoleMatrixNotPersistedError) {
        toast.error(t('roles.form.matrixError'))
        onSaved?.()
        return
      }
      toast.error(t('roles.form.error'))
    }
  }

  const permissions = permissionsQuery.data ?? []
  const visible = permissions.filter((item) => item.name.toLowerCase().includes(filter.trim().toLowerCase()))

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto wrap-anywhere sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>
            {role?.id ? t('roles.form.editTitle') : t('roles.form.addTitle')}
          </DialogTitle>
          <DialogDescription>{t('roles.form.description')}</DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="role-name">{t('roles.form.name')}</Label>
            <Input id="role-name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="role-description">{t('roles.form.descriptionField')}</Label>
            <Input id="role-description" value={description} onChange={(e) => setDescription(e.target.value)} />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="role-platform-scope">{t('roles.form.platformScope')}</Label>
              <FlatSelect
                id="role-platform-scope"
                value={platformScope}
                options={platformScopeOptions}
                onChange={(value) => setPlatformScope(value as PlatformScope)}
              />
              <p className="text-xs text-muted-foreground">{t('roles.form.platformScopeHint')}</p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="role-access-level">{t('roles.form.accessLevel')}</Label>
              <FlatSelect
                id="role-access-level"
                value={accessLevel}
                options={accessLevelOptions}
                onChange={(value) => setAccessLevel(value as AccessLevel)}
              />
              <p className="text-xs text-muted-foreground">{t('roles.form.accessLevelHint')}</p>
            </div>
          </div>
          {matrixUnavailable && <p role="alert" className="text-destructive">{t('roles.matrixLoadError')}</p>}
          <fieldset className="min-w-0 space-y-2">
            <legend className="text-sm font-medium">
              {t('roles.form.permissions')} <span className="text-muted-foreground">({selectedPermissionIds.length})</span>
            </legend>
            {permissionsQuery.isPending ? (
              <p role="status">{t('common.loading')}</p>
            ) : permissionsQuery.isError ? (
              <div role="alert" className="flex items-center justify-between gap-2 text-destructive">
                {t('common.loadError')}
                <Button type="button" variant="outline" onClick={() => void permissionsQuery.refetch()}>
                  {t('common.retry')}
                </Button>
              </div>
            ) : (
              <>
                <ManagementSearch value={filter} onChange={setFilter} placeholder={t('roles.form.search')} />
                <div className="max-h-52 divide-y overflow-y-auto rounded-lg border">
                  {visible.map((permission) => (
                    <label key={permission.id} className="flex cursor-pointer items-center gap-2 px-3 py-2 hover:bg-muted/40">
                      <input
                        type="checkbox" className="size-4 shrink-0 accent-primary"
                        checked={selectedPermissionIds.includes(permission.id)}
                        onChange={() => togglePermission(permission)}
                      />
                      {permission.name}
                    </label>
                  ))}
                  {!visible.length && (
                    <p className="p-3 text-center text-muted-foreground">
                      {t(filter.trim() ? 'common.list.noMatches' : 'common.emptyList')}
                    </p>
                  )}
                </div>
              </>
            )}
          </fieldset>
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" disabled={unavailable || !name.trim() || upsertMutation.isPending} onClick={() => void handleSave()}>
            {t(upsertMutation.isPending ? 'common.saving' : 'common.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
