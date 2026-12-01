"use client"

import { useSession } from "next-auth/react"
import { useTheme } from "next-themes"
import { useRouter } from "next/navigation"
import {
  ChevronsUpDown,
  CircleFadingArrowUp,
  LogIn,
  LogOut,
  Moon,
  Sun,
  User,
} from "lucide-react"

import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { useLogout } from "@/features/profile/hooks/use-logout"
import { publicEnv } from "@/lib/config/public-env"
import { cn } from "@/lib/utils"

type UserMenuProps = {
  collapsed?: boolean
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

export function UserMenu({ collapsed = false }: UserMenuProps) {
  const { data: session, status } = useSession()
  const { setTheme, resolvedTheme } = useTheme()
  const router = useRouter()
  const { logout, isPending } = useLogout()

  const user = session?.user
  const isAuthenticated = status === "authenticated" && Boolean(user)
  const isDark = resolvedTheme === "dark"

  const trigger = (
    <DropdownMenuTrigger asChild>
      <Button
        type="button"
        variant="ghost"
        size={collapsed ? "icon" : "default"}
        aria-label={isAuthenticated ? "Open account menu" : "Sign in"}
        className={cn(collapsed ? "mx-auto" : "w-full justify-start")}
      >
        <span
          className={cn(
            "flex min-w-0 items-center",
            collapsed ? "justify-center" : "w-full gap-3",
          )}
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
        </span>
      </Button>
    </DropdownMenuTrigger>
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

      <DropdownMenuContent align="start" sideOffset={8} className="w-60">
        <DropdownMenuLabel>
          <span className="flex flex-col gap-1 py-1">
            <span className="flex items-center gap-2">
              <span className="truncate text-sm font-medium">
                {user?.name ?? "Guest"}
              </span>
              {publicEnv.envType === "preview" ? (
                <span className="rounded-full bg-blue-500/10 px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-blue-700 dark:text-blue-500">
                  Preview
                </span>
              ) : null}
            </span>
            <span className="truncate text-xs text-muted-foreground">
              {user?.email ?? "Not signed in"}
            </span>
          </span>
        </DropdownMenuLabel>

        <DropdownMenuSeparator />

        {isAuthenticated ? (
          <>
            <DropdownMenuItem onSelect={() => router.push("/profile")}>
              <User />
              Profile
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => router.push("/upgrade")}>
              <CircleFadingArrowUp />
              Upgrade Plan
            </DropdownMenuItem>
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
