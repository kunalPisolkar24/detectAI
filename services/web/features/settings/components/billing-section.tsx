"use client"

import { useRouter } from "next/navigation"
import { CreditCard } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { SettingsSection } from "@/features/settings/components/settings-section"
import { UsageStats } from "@/features/settings/components/usage-stats"
import { useUsage } from "@/features/settings/hooks/use-usage"
import { publicEnv } from "@/lib/config/public-env"

export function BillingSection() {
  const router = useRouter()
  const { usage, isPending, error, refetch } = useUsage()
  const isPreview = publicEnv.envType === "preview"

  return (
    <SettingsSection title="Billing" description="Your current plan and usage.">
      <div className="space-y-6">
        {isPending ? (
          <p className="text-sm text-muted-foreground">Loading billing...</p>
        ) : error || !usage ? (
          <div className="space-y-3">
            <p className="text-sm text-destructive">Unable to load billing details.</p>
            <Button type="button" variant="outline" size="sm" onClick={refetch}>
              Try again
            </Button>
          </div>
        ) : (
          <>
            <div
              className={
                usage.premium
                  ? "rounded-xl border border-purple-500/20 bg-purple-500/5 p-6"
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
                  <Button type="button" variant="brand" onClick={() => router.push("/upgrade")}>
                    Upgrade plan
                  </Button>
                )}
              </div>
            </div>

            <div className="rounded-xl border bg-card p-6">
              <h3 className="text-base font-semibold">Payment method</h3>
              <div className="mt-4 flex flex-col items-center gap-3 py-4 text-center">
                <span className="flex size-10 items-center justify-center rounded-full bg-secondary text-muted-foreground">
                  <CreditCard className="size-5" aria-hidden="true" />
                </span>
                <p className="max-w-sm text-sm text-muted-foreground">
                  {isPreview
                    ? "Preview mode — no real payment method is stored."
                    : "No payment method on file."}
                </p>
              </div>
            </div>
          </>
        )}
      </div>
    </SettingsSection>
  )
}
