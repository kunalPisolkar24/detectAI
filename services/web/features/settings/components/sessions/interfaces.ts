import type { UserSession } from "@/features/settings/types"

export interface SessionRowProps {
  session: UserSession
  onRevoke: (session: UserSession) => void
  isRevoking: boolean
  onSignOut: () => void
  isSigningOut: boolean
}
