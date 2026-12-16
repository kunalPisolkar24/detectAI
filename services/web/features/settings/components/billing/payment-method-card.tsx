"use client"

import { CreditCard } from "lucide-react"

import { Button } from "@/components/ui/button"
import { ErrorPill } from "@/components/ui/error-pill"
import {
  paymentMethodSignature,
  usePaymentMethods,
} from "@/features/settings/hooks/use-payment-methods"
import { usePaymentMethodUpdate } from "@/features/settings/hooks/use-payment-method-update"
import { useSubscription } from "@/features/upgrade/hooks/use-subscription"
import { publicEnv } from "@/lib/config/public-env"
import type { PaymentMethod } from "@/lib/users/types"

const METHOD_LABELS: Record<string, string> = {
  upi: "UPI",
  paypal: "PayPal",
  card: "Card",
  apple_pay: "Apple Pay",
  google_pay: "Google Pay",
  wechat_pay: "WeChat Pay",
  alipay: "Alipay",
  pix: "Pix",
  blik: "BLIK",
  mb_way: "MB WAY",
  kakao_pay: "Kakao Pay",
  naver_pay: "Naver Pay",
  payco: "Payco",
  samsung_pay: "Samsung Pay",
  ideal: "iDEAL",
  wire_transfer: "Wire transfer",
  south_korea_local_card: "Korean Card",
  korea_local: "Korean Local",
}

function formatMethodType(type: string): string {
  const label = METHOD_LABELS[type]
  if (label) return label
  return (
    type
      .split("_")
      .filter(Boolean)
      .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
      .join(" ") || "Payment method"
  )
}

function describeMethod(method: PaymentMethod): { title: string; subtitle: string | null } {
  if (method.type === "paypal" && method.paypalEmail) {
    return { title: "PayPal", subtitle: method.paypalEmail }
  }

  if (method.type === "upi") {
    return { title: "UPI", subtitle: "UPI Autopay" }
  }

  if (method.type === "card" || method.last4) {
    const brand = method.brand ? method.brand.charAt(0).toUpperCase() + method.brand.slice(1) : "Card"
    const title = method.last4 ? `${brand} •••• ${method.last4}` : brand
    const subtitle =
      method.expiryMonth > 0 && method.expiryYear > 0
        ? `Expires ${String(method.expiryMonth).padStart(2, "0")}/${method.expiryYear}`
        : null
    return { title, subtitle }
  }

  return {
    title: method.type ? formatMethodType(method.type) : "Payment method",
    subtitle: method.paypalEmail || null,
  }
}

export function PaymentMethodCard() {
  const { paymentMethods, isPending: methodsPending, error, refetch, isRefetching } =
    usePaymentMethods()
  const { subscription, isPending: subscriptionPending } = useSubscription()

  const latest = paymentMethods[0] ?? null
  const canUpdate = subscription?.status === "active" || subscription?.status === "past_due"
  const { status, openUpdate } = usePaymentMethodUpdate(
    latest ? paymentMethodSignature(latest) : null,
  )
  const details = latest ? describeMethod(latest) : null

  return (
    <div className="rounded-xl border bg-card p-6">
      <h3 className="text-base font-semibold">Payment method</h3>
      {methodsPending || subscriptionPending ? (
        <p className="mt-4 text-sm text-muted-foreground">Loading payment method...</p>
      ) : error ? (
        <div className="mt-4">
          <ErrorPill onRetry={refetch} isRetrying={isRefetching}>
            Unable to load payment method.
          </ErrorPill>
        </div>
      ) : (
        <div className="mt-4 space-y-4">
          {details ? (
            <div className="flex items-center gap-3">
              <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-blue-500/10 text-blue-600 dark:text-blue-400">
                <CreditCard className="size-5" aria-hidden="true" />
              </span>
              <div>
                <p className="text-sm font-medium">{details.title}</p>
                {details.subtitle ? (
                  <p className="text-sm text-muted-foreground">{details.subtitle}</p>
                ) : null}
              </div>
            </div>
          ) : (
            <div className="flex flex-col items-center gap-3 py-4 text-center">
              <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-blue-500/10 text-blue-600 dark:text-blue-400">
                <CreditCard className="size-5" aria-hidden="true" />
              </span>
              <p className="max-w-sm text-sm text-muted-foreground">No payment method on file.</p>
            </div>
          )}
          {canUpdate ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={status !== "idle" || !publicEnv.paddle.isConfigured}
              onClick={() => void openUpdate()}
            >
              {status === "idle" ? "Update payment method" : "Updating…"}
            </Button>
          ) : null}
        </div>
      )}
    </div>
  )
}
