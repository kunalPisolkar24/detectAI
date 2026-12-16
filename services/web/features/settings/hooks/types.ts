import type { UserProfile } from "@/features/settings/types"
import type { LinkedAccount, PaymentMethod, SessionSummary, Usage } from "@/lib/users/types"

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

export type PaymentMethodsResponse = {
  paymentMethods: PaymentMethod[]
}
