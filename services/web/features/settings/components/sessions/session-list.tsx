"use client"

import { ErrorPill } from "@/components/ui/error-pill"
import { SessionRow } from "@/features/settings/components/sessions/session-row"
import { useSessionList } from "@/features/settings/hooks/use-session-list"

export function SessionList() {
  const {
    sessions,
    isPending,
    error,
    refetch,
    isRefetching,
    revoke,
    revokingId,
    revokeError,
    signOutCurrent,
    isSigningOut,
    logoutErrorMessage,
  } = useSessionList()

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
              onSignOut={signOutCurrent}
              isSigningOut={isSigningOut}
            />
          ))}
        </ul>
      )}
      {revokeError ? (
        <p className="text-sm text-destructive">Unable to revoke that session. Please try again.</p>
      ) : null}
      {logoutErrorMessage ? (
        <p className="text-sm text-destructive">{logoutErrorMessage}</p>
      ) : null}
    </div>
  )
}
