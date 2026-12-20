"use client"

import { useRouter } from "next/navigation"

import { UPGRADE_ROUTE } from "@/features/chat/constants"
import type {
  UseMenuNavigationOptions,
  UseMenuNavigationReturn,
} from "@/features/chat/hooks/layout/user-menu/interfaces"

export function useMenuNavigation({
  onNavigate,
  closeDrawer,
}: UseMenuNavigationOptions): UseMenuNavigationReturn {
  const router = useRouter()

  function navigateTo(path: string, fromDrawer: boolean) {
    if (fromDrawer) {
      closeDrawer()
      onNavigate?.()
    }
    router.push(path)
  }

  function navigate(path: string) {
    navigateTo(path, false)
  }

  function navigateFromDrawer(path: string) {
    navigateTo(path, true)
  }

  function selectUpgrade() {
    navigateTo(UPGRADE_ROUTE, false)
  }

  function selectUpgradeFromDrawer() {
    navigateTo(UPGRADE_ROUTE, true)
  }

  return { navigate, navigateFromDrawer, selectUpgrade, selectUpgradeFromDrawer }
}
