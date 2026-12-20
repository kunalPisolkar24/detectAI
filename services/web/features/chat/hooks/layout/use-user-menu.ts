"use client"

import { useState } from "react"

import { useSession } from "next-auth/react"
import { useTheme } from "next-themes"
import { useRouter } from "next/navigation"

import { useLogout } from "@/features/settings/hooks/use-logout"
import { useUsage } from "@/features/settings/hooks/use-usage"
import { initialsFor } from "@/features/settings/utils/profile/initials-for"
import { useIsMobile } from "@/hooks/use-mobile"

import { UPGRADE_ROUTE } from "@/features/chat/constants"
import type { UseUserMenuOptions, UseUserMenuReturn } from "@/features/chat/hooks/interfaces"

export function useUserMenu(options?: UseUserMenuOptions): UseUserMenuReturn {
  const { data: session, status } = useSession()
  const { setTheme, resolvedTheme } = useTheme()
  const router = useRouter()
  const { logout, isPending } = useLogout()
  const { usage } = useUsage()
  const isMobile = useIsMobile()
  const [drawerOpen, setDrawerOpen] = useState(false)

  const user = session?.user
  const isAuthenticated = status === "authenticated" && Boolean(user)
  const isDark = resolvedTheme === "dark"

  function navigate(path: string) {
    router.push(path)
  }

  function navigateFromDrawer(path: string) {
    setDrawerOpen(false)
    options?.onNavigate?.()
    router.push(path)
  }

  function signOut() {
    logout()
  }

  function signOutFromDrawer() {
    setDrawerOpen(false)
    logout()
  }

  function selectUpgrade() {
    router.push(UPGRADE_ROUTE)
  }

  function selectUpgradeFromDrawer() {
    setDrawerOpen(false)
    options?.onNavigate?.()
    router.push(UPGRADE_ROUTE)
  }

  return {
    userName: user?.name ?? "Guest",
    userEmail: user?.email ?? "Not signed in",
    userImage: user?.image ?? undefined,
    avatarAltName: user?.name ?? "User",
    tooltipLabel: user?.name ?? "Account",
    initials: initialsFor(user?.name ?? ""),
    isAuthenticated,
    isDark,
    isMobile: Boolean(isMobile),
    drawerOpen,
    setDrawerOpen,
    showUpgrade: Boolean(usage && !usage.premium),
    logoutPending: isPending,
    toggleTheme: () => setTheme(isDark ? "light" : "dark"),
    navigate,
    navigateFromDrawer,
    signOut,
    signOutFromDrawer,
    selectUpgrade,
    selectUpgradeFromDrawer,
  }
}
