"use client"

import { Button } from "@/components/ui/button"
import { useLogout } from "@/features/profile/hooks/use-logout"
import { useMe } from "@/features/profile/hooks/use-me"

export function ProfileSummary() {
  const { data: user, isPending, error } = useMe()
  const session = useLogout()

  if (isPending) return <p className="text-muted-foreground">Loading profile...</p>

  const signOutControls = (
    <>
      <div className="flex flex-wrap gap-3">
        <Button
          type="button"
          variant="outline"
          disabled={session.isPending}
          onClick={() => session.logout()}
        >
          Sign out
        </Button>
        <Button
          type="button"
          variant="destructive"
          disabled={session.isPending}
          onClick={() => session.logoutAll()}
        >
          Sign out everywhere
        </Button>
      </div>
      {session.errorMessage ? <p className="text-sm text-destructive">{session.errorMessage}</p> : null}
    </>
  )

  if (error || !user) {
    return (
      <div className="space-y-6">
        <p className="text-destructive">Unable to load profile.</p>
        <div className="space-y-3 border-t pt-6">{signOutControls}</div>
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <div className="space-y-1">
        <h1 className="text-2xl font-semibold">{user.name}</h1>
        <p className="text-muted-foreground">{user.email}</p>
      </div>
      <div className="space-y-3 border-t pt-6">{signOutControls}</div>
    </div>
  )
}
