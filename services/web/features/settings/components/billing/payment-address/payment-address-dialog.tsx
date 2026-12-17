"use client"

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { PaymentAddressForm } from "@/features/settings/components/billing/payment-address/payment-address-form"
import type { PaymentAddressDialogProps } from "@/features/settings/components/billing/payment-address/interfaces"

export function PaymentAddressDialog({
  open,
  onOpenChange,
  initialValues,
  onSubmit,
  isPending,
  errorMessage,
}: PaymentAddressDialogProps) {
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (isPending) return
        onOpenChange(next)
      }}
    >
      <DialogContent
        showCloseButton={false}
        className="max-h-dvh overflow-y-auto sm:max-w-lg"
      >
        <DialogHeader>
          <DialogTitle>Update payment address</DialogTitle>
          <DialogDescription>
            This address is used for your subscription billing.
          </DialogDescription>
        </DialogHeader>
        <PaymentAddressForm
          initialValues={initialValues}
          onSubmit={onSubmit}
          onCancel={() => onOpenChange(false)}
          isPending={isPending}
          errorMessage={errorMessage}
        />
      </DialogContent>
    </Dialog>
  )
}
