import { CreditCard } from "lucide-react"

export function PaymentMethodCard() {
  return (
    <div className="rounded-xl border bg-card p-6">
      <h3 className="text-base font-semibold">Payment method</h3>
      <div className="mt-4 flex flex-col items-center gap-3 py-4 text-center">
        <span className="flex size-10 items-center justify-center rounded-lg bg-secondary text-muted-foreground">
          <CreditCard className="size-5" aria-hidden="true" />
        </span>
        <p className="max-w-sm text-sm text-muted-foreground">No payment method on file.</p>
      </div>
    </div>
  )
}
