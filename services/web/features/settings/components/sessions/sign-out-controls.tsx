"use client"

import { Button } from "@/components/ui/button"
import { ConfirmActionDialog } from "@/components/ui/confirm-action-dialog"
import { useLogout } from "@/features/settings/hooks/use-logout"

export function SignOutControls() {
  const session = useLogout()

  return (
    <div className="flex flex-col items-end gap-2">
      <ConfirmActionDialog
        trigger={
          <Button type="button" variant="destructive" disabled={session.isPending}>
            Sign out everywhere
          </Button>
        }
        title="Sign out everywhere?"
        description="All sessions on all devices, including this one, will be signed out immediately. This cannot be undone."
        actionLabel="Sign out everywhere"
        pendingLabel="Signing out..."
        isPending={session.isPending}
        onConfirm={() => session.logoutAll()}
      />
      {session.errorMessage ? (
        <p className="text-right text-sm text-destructive">{session.errorMessage}</p>
      ) : null}
    </div>
  )
}
