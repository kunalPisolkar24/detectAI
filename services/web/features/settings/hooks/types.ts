import type { UserProfile } from "@/features/settings/types"
import type { LinkedAccount, SessionSummary, Usage } from "@/lib/users/client"

export type MeResponse = {
  user: UserProfile
}

export type UsageResponse = {
  usage: Usage
}

export type SessionsResponse = {
  sessions: SessionSummary[]
}

export type LinkedAccountsResponse = {
  accounts: LinkedAccount[]
}
