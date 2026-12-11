"use client"

import { Button } from "@/components/ui/button"
import { SessionRow } from "@/features/settings/components/session-row"
import { useSessions } from "@/features/settings/hooks/use-sessions"

export function SessionList() {
  const { sessions, isPending, error, refetch, revoke, revokingId, revokeError } = useSessions()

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
        <ul className="divide-y rounded-xl border bg-card">
          {sessions.map((session) => (
            <SessionRow
              key={session.id}
              session={session}
              onRevoke={revoke}
              isRevoking={revokingId === session.id}
            />
          ))}
        </ul>
      )}
      {revokeError ? (
        <p className="text-sm text-destructive">Unable to revoke that session. Please try again.</p>
      ) : null}
    </div>
  )
}
