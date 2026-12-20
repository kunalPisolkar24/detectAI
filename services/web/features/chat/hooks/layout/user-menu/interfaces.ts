import type { Dispatch, SetStateAction } from "react"

export interface UseUserIdentityReturn {
  userName: string
  userEmail: string
  userImage?: string
  avatarAltName: string
  tooltipLabel: string
  initials: string
  isAuthenticated: boolean
}

export interface UseLogoutActionReturn {
  signOut: () => void
  logoutPending: boolean
}

export interface UseUpgradeEligibilityReturn {
  showUpgrade: boolean
}

export interface UseMenuNavigationOptions {
  onNavigate?: () => void
  closeDrawer: () => void
}

export interface UseMenuNavigationReturn {
  navigate: (path: string) => void
  navigateFromDrawer: (path: string) => void
  selectUpgrade: () => void
  selectUpgradeFromDrawer: () => void
}

export interface UseUserMenuOptions {
  onNavigate?: () => void
}

export interface UseUserMenuReturn {
  userName: string
  userEmail: string
  userImage?: string
  avatarAltName: string
  tooltipLabel: string
  initials: string
  isAuthenticated: boolean
  isDark: boolean
  isMobile: boolean
  drawerOpen: boolean
  setDrawerOpen: Dispatch<SetStateAction<boolean>>
  showUpgrade: boolean
  logoutPending: boolean
  toggleTheme: () => void
  navigate: (path: string) => void
  navigateFromDrawer: (path: string) => void
  signOut: () => void
  signOutFromDrawer: () => void
  selectUpgrade: () => void
  selectUpgradeFromDrawer: () => void
}
