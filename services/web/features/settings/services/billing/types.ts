import type { PaymentMethod, Subscription } from "@/lib/users/types"

export type PaymentMethodsResponse = {
  paymentMethods: PaymentMethod[]
}

export type UpdatePaymentAddressResponse = {
  subscription: Subscription
}

export type SubscriptionManagementResponse = {
  subscription: Subscription
}
