import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { PlanCardProps } from "@/features/settings/components/billing/interfaces"
import { UsageStats } from "@/features/settings/components/billing/usage-stats"

export function PlanCard({ usage, onUpgrade }: PlanCardProps) {
  return (
    <div
      className={
        usage.premium
          ? "rounded-xl border border-purple-500/20 bg-purple-500/[0.01] p-6"
          : "rounded-xl border bg-card p-6"
      }
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h3 className="text-xl font-semibold">
            {usage.premium ? "Premium plan" : "Free plan"}
          </h3>
          <p className="text-sm text-muted-foreground">
            {usage.premium
              ? "Advanced AI detection models with unlimited scans."
              : "Standard AI detection within daily usage limits."}
          </p>
        </div>
        {usage.premium ? (
          <Badge variant="brand">Premium</Badge>
        ) : (
          <Badge variant="secondary">Free</Badge>
        )}
      </div>

      <div className="mt-6 border-t pt-6">
        <UsageStats usage={usage} />
      </div>

      <div className="mt-6 space-y-2">
        {usage.premium ? (
          <>
            <Button type="button" variant="destructive" disabled>
              Cancel subscription
            </Button>
            <p className="text-xs text-muted-foreground">
              Subscription cancellation is coming soon.
            </p>
          </>
        ) : (
          <Button type="button" variant="brand" size="cta-sm" onClick={onUpgrade}>
            Upgrade now
          </Button>
        )}
      </div>
    </div>
  )
}
