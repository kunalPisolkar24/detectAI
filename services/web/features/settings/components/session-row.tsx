"use client"

import { Monitor, Smartphone, Tablet } from "lucide-react"

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { UserSession } from "@/features/settings/types/settings"
import { formatDateTime } from "@/features/settings/utils/format-date"

interface SessionRowProps {
  session: UserSession
  onRevoke: (session: UserSession) => void
  isRevoking: boolean
  onSignOut: () => void
  isSigningOut: boolean
}

function capitalize(value: string): string {
  return value.charAt(0).toUpperCase() + value.slice(1)
}

function deviceLabel(session: UserSession): string {
  const deviceType = session.deviceType ? capitalize(session.deviceType) : ""
  const parts = [deviceType, session.os, session.browser].filter(Boolean)
  return parts.length > 0 ? parts.join(" · ") : "Unknown device"
}

function formatIpAddress(ipAddress: string): string {
  if (ipAddress === "::1") return "127.0.0.1"

  const mappedPrefix = "::ffff:"
  if (ipAddress.startsWith(mappedPrefix)) {
    const ipv4 = ipAddress.slice(mappedPrefix.length)
    if (ipv4.includes(".")) return ipv4
  }

  return ipAddress
}

function locationLabel(session: UserSession): string {
  const place = [session.city, session.countryCode].filter(Boolean).join(", ")
  const ipAddress = session.ipAddress ? formatIpAddress(session.ipAddress) : ""
  return [place, ipAddress].filter(Boolean).join(" · ")
}

export function SessionRow({ session, onRevoke, isRevoking, onSignOut, isSigningOut }: SessionRowProps) {
  const deviceType = session.deviceType.toLowerCase()
  const lastSeen = formatDateTime(session.lastSeenAt)
  const expires = formatDateTime(session.expiresAt)
  const location = locationLabel(session)

  return (
    <li className="flex flex-wrap items-center gap-4 p-4">
      <span
        className={`flex size-10 shrink-0 items-center justify-center rounded-lg ${
          session.current
            ? "bg-blue-500/10 text-blue-600 dark:text-blue-400"
            : "bg-secondary text-muted-foreground"
        }`}
      >
        {deviceType.includes("mobile") ? (
          <Smartphone className="size-5" aria-hidden="true" />
        ) : deviceType.includes("tablet") ? (
          <Tablet className="size-5" aria-hidden="true" />
        ) : (
          <Monitor className="size-5" aria-hidden="true" />
        )}
      </span>

      <div className="min-w-0 flex-1 basis-48 space-y-1">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
          <span className="truncate">{deviceLabel(session)}</span>
          {session.current ? <Badge variant="brandSoft">Current</Badge> : null}
        </p>
        {location ? <p className="truncate text-xs text-muted-foreground">{location}</p> : null}
        <p className="text-xs text-muted-foreground">
          {lastSeen ? `Last seen ${lastSeen}` : "Last seen unknown"}
          {expires ? ` · Expires ${expires}` : ""}
        </p>
      </div>

      {session.current ? (
        <AlertDialog>
          <AlertDialogTrigger asChild>
            <Button type="button" variant="outline" size="sm" disabled={isSigningOut}>
              Sign out
            </Button>
          </AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Sign out of this device?</AlertDialogTitle>
              <AlertDialogDescription>
                {deviceLabel(session)} will be signed out. Your other sessions will stay signed in.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel disabled={isSigningOut}>Cancel</AlertDialogCancel>
              <AlertDialogAction
                variant="destructive"
                disabled={isSigningOut}
                onClick={onSignOut}
              >
                {isSigningOut ? "Signing out..." : "Sign out"}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      ) : (
        <AlertDialog>
          <AlertDialogTrigger asChild>
            <Button type="button" variant="outline" size="sm" disabled={isRevoking}>
              Revoke
            </Button>
          </AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Revoke this session?</AlertDialogTitle>
              <AlertDialogDescription>
                {deviceLabel(session)} will be signed out immediately. This cannot be undone.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel disabled={isRevoking}>Cancel</AlertDialogCancel>
              <AlertDialogAction
                variant="destructive"
                disabled={isRevoking}
                onClick={() => onRevoke(session)}
              >
                {isRevoking ? "Revoking..." : "Revoke session"}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </li>
  )
}
