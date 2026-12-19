"use client"

import { useState } from "react"
import type { CSSProperties, ReactNode } from "react"

import { useSession } from "next-auth/react"
import { useTheme } from "next-themes"
import { useRouter } from "next/navigation"
import {
  ChevronsUpDown,
  CircleFadingArrowUp,
  LogIn,
  LogOut,
  Moon,
  Settings,
  Sun,
} from "lucide-react"

import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { Button } from "@/components/ui/button"
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@/components/ui/drawer"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { useLogout } from "@/features/settings/hooks/use-logout"
import { useUsage } from "@/features/settings/hooks/use-usage"
import { useIsMobile } from "@/hooks/use-mobile"

type UserMenuProps = {
  collapsed?: boolean
  onNavigate?: () => void
}

function DrawerMenuRow({
  disabled,
  onClick,
  children,
}: {
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="account"
      disabled={disabled}
      onClick={onClick}
      className="w-full"
    >
      {children}
    </Button>
  )
}

function UpgradePlanMenuItem({
  presentation,
  onNavigate,
}: {
  presentation: "dropdown" | "drawer"
  onNavigate?: () => void
}) {
  const router = useRouter()
  const { usage } = useUsage()

  if (!usage || usage.premium) return null

  function handleSelect() {
    onNavigate?.()
    router.push("/upgrade")
  }

  if (presentation === "drawer") {
    return (
      <DrawerMenuRow onClick={handleSelect}>
        <CircleFadingArrowUp />
        Upgrade Plan
      </DrawerMenuRow>
    )
  }

  return (
    <DropdownMenuItem onSelect={handleSelect}>
      <CircleFadingArrowUp />
      Upgrade Plan
    </DropdownMenuItem>
  )
}

function initialsFor(name: string | null | undefined): string {
  if (!name) return "U"

  return name
    .split(" ")
    .filter(Boolean)
    .map((part) => part[0])
    .join("")
    .slice(0, 2)
    .toUpperCase()
}

export function UserMenu({ collapsed = false, onNavigate }: UserMenuProps) {
  const { data: session, status } = useSession()
  const { setTheme, resolvedTheme } = useTheme()
  const router = useRouter()
  const { logout, isPending } = useLogout()
  const isMobile = useIsMobile()
  const [drawerOpen, setDrawerOpen] = useState(false)

  const user = session?.user
  const isAuthenticated = status === "authenticated" && Boolean(user)
  const isDark = resolvedTheme === "dark"

  function navigateFromDrawer(path: string) {
    setDrawerOpen(false)
    onNavigate?.()
    router.push(path)
  }

  function handleSignOutFromDrawer() {
    setDrawerOpen(false)
    logout()
  }

  const triggerButton = (
    <Button
      type="button"
      variant="ghost"
      size={collapsed ? "icon" : "account"}
      aria-label={isAuthenticated ? "Open account menu" : "Sign in"}
      className={collapsed ? "mx-auto" : "w-full"}
    >
      <Avatar>
        <AvatarImage
          src={user?.image ?? undefined}
          alt={user?.name ?? "User"}
        />
        <AvatarFallback brand>{initialsFor(user?.name)}</AvatarFallback>
      </Avatar>
      {!collapsed && (
        <>
          <span className="flex min-w-0 flex-1 flex-col items-start text-left">
            <span className="w-full truncate text-sm font-medium">
              {user?.name ?? "Guest"}
            </span>
            <span className="w-full truncate text-xs text-muted-foreground">
              {user?.email ?? "Not signed in"}
            </span>
          </span>
          <ChevronsUpDown className="size-4 shrink-0 opacity-50" />
        </>
      )}
    </Button>
  )

  const identityLabel = (
    <span className="flex flex-col gap-1 py-1">
      <span className="flex items-center gap-2">
        <span className="truncate text-sm font-medium">
          {user?.name ?? "Guest"}
        </span>
      </span>
      <span className="truncate text-xs text-muted-foreground">
        {user?.email ?? "Not signed in"}
      </span>
    </span>
  )

  if (isMobile && !collapsed) {
    return (
      <Drawer open={drawerOpen} showSwipeHandle onOpenChange={setDrawerOpen}>
        <DrawerTrigger render={triggerButton} />

        <DrawerContent style={{ "--drawer-inset": "12px" } as CSSProperties}>
          <DrawerHeader>
            <DrawerTitle>{user?.name ?? "Guest"}</DrawerTitle>
            <DrawerDescription>
              {user?.email ?? "Not signed in"}
            </DrawerDescription>
          </DrawerHeader>

          <div className="flex flex-col gap-1 px-3 pt-4 pb-6">
            {isAuthenticated ? (
              <>
                <DrawerMenuRow onClick={() => navigateFromDrawer("/settings")}>
                  <Settings />
                  Settings
                </DrawerMenuRow>
                <UpgradePlanMenuItem
                  presentation="drawer"
                  onNavigate={() => {
                    setDrawerOpen(false)
                    onNavigate?.()
                  }}
                />
              </>
            ) : (
              <DrawerMenuRow onClick={() => navigateFromDrawer("/login")}>
                <LogIn />
                Sign in
              </DrawerMenuRow>
            )}

            <div className="my-2 h-px bg-border" />

            {/* Theme toggle keeps the drawer open so the change is visible immediately */}
            <DrawerMenuRow onClick={() => setTheme(isDark ? "light" : "dark")}>
              {isDark ? <Sun /> : <Moon />}
              {isDark ? "Light mode" : "Dark mode"}
            </DrawerMenuRow>

            {isAuthenticated ? (
              <>
                <div className="my-2 h-px bg-border" />
                <DrawerMenuRow
                  disabled={isPending}
                  onClick={handleSignOutFromDrawer}
                >
                  <LogOut />
                  Sign out
                </DrawerMenuRow>
              </>
            ) : null}
          </div>
        </DrawerContent>
      </Drawer>
    )
  }

  const trigger = (
    <DropdownMenuTrigger asChild>{triggerButton}</DropdownMenuTrigger>
  )

  return (
    <DropdownMenu>
      {collapsed ? (
        <Tooltip>
          <TooltipTrigger asChild>{trigger}</TooltipTrigger>
          <TooltipContent side="right">{user?.name ?? "Account"}</TooltipContent>
        </Tooltip>
      ) : (
        trigger
      )}

      <DropdownMenuContent
        align="start"
        side="top"
        sideOffset={12}
        className="w-60"
      >
        <DropdownMenuLabel>{identityLabel}</DropdownMenuLabel>

        <DropdownMenuSeparator />

        {isAuthenticated ? (
          <>
            <DropdownMenuItem onSelect={() => router.push("/settings")}>
              <Settings />
              Settings
            </DropdownMenuItem>
            <UpgradePlanMenuItem presentation="dropdown" />
          </>
        ) : (
          <DropdownMenuItem onSelect={() => router.push("/login")}>
            <LogIn />
            Sign in
          </DropdownMenuItem>
        )}

        <DropdownMenuSeparator />

        <DropdownMenuItem onSelect={() => setTheme(isDark ? "light" : "dark")}>
          {isDark ? <Sun /> : <Moon />}
          {isDark ? "Light mode" : "Dark mode"}
        </DropdownMenuItem>

        {isAuthenticated ? (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              disabled={isPending}
              onSelect={() => logout()}
            >
              <LogOut />
              Sign out
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
