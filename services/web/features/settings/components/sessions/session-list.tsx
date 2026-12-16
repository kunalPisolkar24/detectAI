"use client"

import { ErrorPill } from "@/components/ui/error-pill"
import { SessionRow } from "@/features/settings/components/sessions/session-row"
import { useLogout } from "@/features/settings/hooks/use-logout"
import { useSessions } from "@/features/settings/hooks/use-sessions"

export function SessionList() {
  const { sessions, isPending, error, refetch, isRefetching, revoke, revokingId, revokeError } =
    useSessions()
  const logout = useLogout()

  if (isPending) {
    return <p className="text-sm text-muted-foreground">Loading sessions...</p>
  }

  if (error) {
    return (
      <ErrorPill onRetry={refetch} isRetrying={isRefetching}>
        Unable to load sessions.
      </ErrorPill>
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
