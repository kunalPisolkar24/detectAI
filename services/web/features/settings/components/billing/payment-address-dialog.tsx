"use client"

import { AlertDialog } from "@base-ui/react/alert-dialog"

import { PaymentAddressForm } from "@/features/settings/components/billing/payment-address-form"
import type { PaymentAddressDialogProps } from "@/features/settings/components/billing/interfaces"

export function PaymentAddressDialog({
  open,
  onOpenChange,
  initialValues,
  onSubmit,
  isPending,
  errorMessage,
}: PaymentAddressDialogProps) {
  return (
    <AlertDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (isPending) return
        onOpenChange(next)
      }}
    >
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className="fixed inset-0 z-50 bg-black/50 data-closed:animate-out data-closed:fade-out-0 data-open:animate-in data-open:fade-in-0" />
        <AlertDialog.Popup
          data-slot="alert-dialog-content"
          className="fixed top-1/2 left-1/2 z-50 grid max-h-dvh w-11/12 max-w-lg -translate-x-1/2 -translate-y-1/2 gap-4 overflow-y-auto rounded-lg border bg-background p-6 shadow-lg duration-200 data-closed:animate-out data-closed:fade-out-0 data-closed:zoom-out-95 data-open:animate-in data-open:fade-in-0 data-open:zoom-in-95"
        >
          <div className="flex flex-col gap-2 text-center sm:text-left">
            <AlertDialog.Title className="text-lg font-semibold">
              Update payment address
            </AlertDialog.Title>
            <AlertDialog.Description className="text-sm text-muted-foreground">
              This address is used for your subscription billing.
            </AlertDialog.Description>
          </div>
          <PaymentAddressForm
            initialValues={initialValues}
            onSubmit={onSubmit}
            onCancel={() => onOpenChange(false)}
            isPending={isPending}
            errorMessage={errorMessage}
          />
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
