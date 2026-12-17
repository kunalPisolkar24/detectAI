import type { UserProfile } from "@/features/settings/types"
import type {
  LinkedAccount,
  PaymentTransaction,
  SessionSummary,
  Usage,
} from "@/lib/users/types"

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

export type TransactionsResponse = {
  transactions: PaymentTransaction[]
  totalCount: number
  offset: number
  pageSize: number
}

export type TransactionInvoiceResponse = {
  url: string
  expiresAt: string | null
}

export type PaymentMethodUpdateStatus = "idle" | "opening" | "updating"
