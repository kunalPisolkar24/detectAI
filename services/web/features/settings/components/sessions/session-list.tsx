"use client"

import { Button } from "@/components/ui/button"
import { SessionRow } from "@/features/settings/components/sessions/session-row"
import { useLogout } from "@/features/settings/hooks/use-logout"
import { useSessions } from "@/features/settings/hooks/use-sessions"

export function SessionList() {
  const { sessions, isPending, error, refetch, revoke, revokingId, revokeError } = useSessions()
  const logout = useLogout()

  if (isPending) {
    return <p className="text-sm text-muted-foreground">Loading sessions...</p>
  }

  if (error) {
    return (
      <div className="space-y-3">
        <p className="text-sm text-destructive">Unable to load sessions.</p>
        <Button type="button" variant="outline" size="sm" onClick={refetch}>
          Try again
        </Button>
      </div>
    )
  }

  return (
    <div className="space-y-3">
      {sessions.length === 0 ? (
        <p className="text-sm text-muted-foreground">No active sessions found.</p>
      ) : (
        <ul className="scrollbar-none max-h-72 divide-y overflow-y-auto overscroll-contain rounded-xl border bg-card">
          {sessions.map((session) => (
            <SessionRow
              key={session.id}
              session={session}
              onRevoke={revoke}
              isRevoking={revokingId === session.id}
              onSignOut={() => logout.logout()}
              isSigningOut={logout.isPending}
            />
          ))}
        </ul>
      )}
      {revokeError ? (
        <p className="text-sm text-destructive">Unable to revoke that session. Please try again.</p>
      ) : null}
      {logout.errorMessage ? (
        <p className="text-sm text-destructive">{logout.errorMessage}</p>
      ) : null}
    </div>
  )
}
