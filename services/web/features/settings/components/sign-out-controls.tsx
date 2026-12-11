"use client"

import { Button } from "@/components/ui/button"
import { useLogout } from "@/features/settings/hooks/use-logout"

export function SignOutControls() {
  const session = useLogout()

  return (
    <div className="space-y-3">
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
      {session.errorMessage ? (
        <p className="text-sm text-destructive">{session.errorMessage}</p>
      ) : null}
    </div>
  )
}
