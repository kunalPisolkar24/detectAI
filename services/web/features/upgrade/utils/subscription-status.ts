import type { SubscriptionStatusView } from "@/features/upgrade/types"

const STATUS_VIEWS: Record<string, SubscriptionStatusView> = {
  active: { label: "Active", tone: "success" },
  trialing: { label: "Trialing", tone: "brand" },
  paused: { label: "Paused", tone: "outline" },
  past_due: { label: "Past due", tone: "destructive" },
  canceled: { label: "Canceled", tone: "destructive" },
}

export function toSubscriptionStatus(status: string): SubscriptionStatusView | null {
  if (!status) return null
  return STATUS_VIEWS[status] ?? { label: status, tone: "outline" }
}
