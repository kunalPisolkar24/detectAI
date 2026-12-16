export interface CheckoutHandlers {
  onCompleted: () => void
  onClosed: () => void
}

export interface OpenCheckoutInput {
  priceId: string
  email: string
  userId: string
  theme: "light" | "dark"
}

export interface ActivationPollingOptions {
  intervalMs?: number
  timeoutMs?: number
}
