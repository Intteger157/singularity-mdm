import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useUpsertUserMutation, useUserRolesQuery } from '@/features/users/hooks/use-users'
import type { UserAccount } from '@/features/users/api/users-api'
import { Button } from '@/components/ui/button'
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
import { FormSelect } from '@/shared/components/FormSelect'
import { SecretInput } from '@/shared/components/SecretInput'
import { toast } from 'sonner'

interface UserFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: UserAccount | null
}

export function UserFormDialog({ open, onOpenChange, user }: UserFormDialogProps) {
  const { t } = useTranslation()
  const isEdit = user != null
  const upsertMutation = useUpsertUserMutation()
  const rolesQuery = useUserRolesQuery(open)

  const [login, setLogin] = useState('')
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [roleId, setRoleId] = useState<number>(0)

  useEffect(() => {
    if (!open) {
      return
    }

    setLogin(user?.login ?? '')
    setName(user?.name ?? '')
    setEmail(user?.email ?? '')
    setPassword('')
    setRoleId(user?.userRole?.id ?? 0)
  }, [open, user])

  const roles = rolesQuery.data ?? []
  const role = roles.find((item) => item.id === roleId)
  const canSave = !rolesQuery.isError && login.trim().length > 0 && role && (isEdit || password.length > 0)

  const handleSave = async () => {
    if (!canSave) {
      return
    }

    try {
      await upsertMutation.mutateAsync({
        user: {
          ...user,
          login: login.trim(),
          name: name.trim() || undefined,
          email: email.trim() || undefined,
          userRole: role,
        },
        newPassword: password || undefined,
      })
      toast.success(isEdit ? t('users.form.updated') : t('users.form.created'))
      onOpenChange(false)
    } catch {
      toast.error(t('users.form.error'))
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto wrap-anywhere sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{isEdit ? t('users.form.editTitle') : t('users.form.addTitle')}</DialogTitle>
          <DialogDescription>{t('users.form.description')}</DialogDescription>
        </DialogHeader>

        <form
          id="user-account-form"
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            if (!upsertMutation.isPending) void handleSave()
          }}
        >
          <div className="space-y-2">
            <Label htmlFor="user-login">{t('users.form.loginLabel')}</Label>
            <Input
              id="user-login"
              required
              value={login}
              onChange={(e) => setLogin(e.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="user-name">{t('users.form.nameLabel')}</Label>
            <Input
              id="user-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="user-email">{t('users.form.emailLabel')}</Label>
            <Input
              id="user-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="off"
            />
          </div>
          <FormSelect
            id="user-role"
            label={t('users.form.roleLabel')}
            value={roleId}
            options={roles.flatMap((item) => item.id ? [{ value: item.id, label: item.name }] : [])}
            disabled={rolesQuery.isLoading || rolesQuery.isError || roles.length === 0}
            placeholder={rolesQuery.isLoading ? t('common.loading') : t('users.form.selectRole')}
            onChange={(value) => setRoleId(Number(value))}
          />
          {rolesQuery.isError ? (
            <div role="alert" className="flex items-center justify-between gap-2 text-destructive">
              {t('common.loadError')}
              <Button type="button" variant="outline" onClick={() => void rolesQuery.refetch()}>{t('common.retry')}</Button>
            </div>
          ) : !rolesQuery.isLoading && (!roles.length || (roleId > 0 && !role)) ? (
            <p role="alert" className="text-sm text-destructive">{t('users.form.roleUnavailable')}</p>
          ) : null}
          <div className="space-y-2">
            <Label htmlFor="user-password">
              {isEdit ? t('users.form.newPasswordLabel') : t('users.form.passwordLabel')}
            </Label>
            <SecretInput
              id="user-password"
              required={!isEdit}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="new-password"
            />
          </div>
        </form>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit" form="user-account-form"
            disabled={upsertMutation.isPending || !canSave}
          >
            {upsertMutation.isPending ? t('common.saving') : t('common.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
