import { TRANSACTION_STATUS_META } from "@/features/settings/components/billing/transactions/constants"
import type { TransactionStatusMeta } from "@/features/settings/components/billing/transactions/interfaces"

export function getTransactionStatusMeta(status: string): TransactionStatusMeta {
  const meta = TRANSACTION_STATUS_META[status.toLowerCase()]
  if (meta) return meta
  const label =
    status
      .split("_")
      .filter(Boolean)
      .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
      .join(" ") || "Unknown"
  return { label, variant: "outline" }
}
