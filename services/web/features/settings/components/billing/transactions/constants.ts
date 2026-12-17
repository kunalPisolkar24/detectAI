import type { TransactionStatusMeta } from "./interfaces"

export const DEFAULT_TRANSACTION_PAGE_SIZE = 10

export const TRANSACTION_PAGE_SIZE_OPTIONS = [10, 20, 50] as const

export const TRANSACTION_SEARCH_DEBOUNCE_MS = 300

export const TRANSACTION_STATUSES = [
  "billed",
  "paid",
  "pending",
  "completed",
  "past_due",
  "canceled",
  "voided",
] as const

export const TRANSACTION_STATUS_META: Record<string, TransactionStatusMeta> = {
  billed: { label: "Billed", variant: "brandSoft" },
  paid: { label: "Paid", variant: "success" },
  pending: { label: "Pending", variant: "secondary" },
  completed: { label: "Completed", variant: "success" },
  past_due: { label: "Past due", variant: "destructive" },
  canceled: { label: "Canceled", variant: "outline" },
  voided: { label: "Voided", variant: "outline" },
  draft: { label: "Draft", variant: "secondary" },
  ready: { label: "Ready", variant: "secondary" },
}
