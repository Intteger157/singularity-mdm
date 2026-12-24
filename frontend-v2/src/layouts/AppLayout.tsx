import { useEffect, useMemo } from 'react'
import { Outlet, useNavigate, useRouterState } from '@tanstack/react-router'
import { AppSidebar } from '@/layouts/AppSidebar'
import { AppTopBar } from '@/layouts/AppTopBar'
import { useConsoleAccessSync } from '@/features/auth/hooks/use-console-access-sync'
import { useConsoleSessionExpiry } from '@/features/auth/hooks/use-console-session-expiry'
import { useAuthStore } from '@/features/auth/store/auth-store'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { buildNavigation } from '@/layouts/navigation'
import {
  Sidebar,
  SidebarInset,
  SidebarProvider,
  useSidebar,
} from '@/components/ui/sidebar'
import { TooltipProvider } from '@/components/ui/tooltip'
import { GlobalUploadManager } from '@/features/upload/components/GlobalUploadManager'
import { PostUploadConfigAssignmentDialog } from '@/features/upload/components/PostUploadConfigAssignmentDialog'
import { ApplicationVersionConfigUpgradeDialog } from '@/features/applications/components/ApplicationVersionConfigUpgradeDialog'

function AppLayoutShell() {
  const navigate = useNavigate()
  const user = useAuthStore((s) => s.user)
  const logout = useAuthStore((s) => s.logout)
  const { isMobile, open, setOpenMobile } = useSidebar()
  const permissions = usePermissions()
  const pathname = useRouterState({ select: (state) => state.location.pathname })
  const platform = useRouterState({ select: (state) => state.location.search.platform })
  const navigation = useMemo(
    () => buildNavigation(pathname, platform, permissions),
    [pathname, platform, permissions],
  )

  // The sheet handles Escape, focus trapping and scroll locking.
  useEffect(() => {
    setOpenMobile(false)
  }, [pathname, platform, isMobile, setOpenMobile])

  useConsoleSessionExpiry()
  useConsoleAccessSync()

  const handleLogout = () => {
    logout()
    void navigate({ to: '/login' })
  }

  return (
    <>
      <AppTopBar navigation={navigation} user={user} onLogout={handleLogout} />

      <div className="flex min-h-0 w-full flex-1 overflow-hidden bg-background text-foreground">
        <Sidebar
          collapsible={isMobile ? 'offcanvas' : 'none'}
          className={open ? 'min-h-0 shrink-0 border-r border-sidebar-border' : 'hidden'}
        >
          <AppSidebar navigation={navigation} />
        </Sidebar>

        <SidebarInset className="min-h-0 min-w-0 w-full overflow-y-auto p-4 md:p-6">
          <div className="mx-auto w-full max-w-none">
            <Outlet />
          </div>
        </SidebarInset>
      </div>

      <GlobalUploadManager />
      <PostUploadConfigAssignmentDialog />
      <ApplicationVersionConfigUpgradeDialog />
    </>
  )
}

export function AppLayout() {
  return (
    <TooltipProvider>
      <SidebarProvider
        data-app-shell
        className="flex h-svh max-h-svh min-h-0 w-full flex-col overflow-hidden"
      >
        <AppLayoutShell />
      </SidebarProvider>
    </TooltipProvider>
  )
}
