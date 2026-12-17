export const LOGOUT_ENDPOINTS = {
  logout: "/api/session/logout",
  logoutAll: "/api/session/logout-all",
} as const

export const LOGOUT_ERROR = "Unable to sign out. Please try again."

export const INVOICE_DOWNLOAD_ERROR = "Unable to download that invoice. Please try again."

export const PAYMENT_ADDRESS_UPDATE_TEXT = {
  successTitle: "Payment address updated",
  successDescription: "Your new payment address will be used for future renewals.",
  invalidDescription: "Please check the address fields and try again.",
  failedDescription: "Unable to save your payment address. Please try again.",
} as const

export const PAYMENT_METHOD_UPDATE_TEXT = {
  startedTitle: "Updating your payment method",
  startedDescription: "Confirming your new payment details…",
  successTitle: "Payment method updated",
  successDescription: "Your new payment method will be used for future renewals.",
  slowTitle: "Still updating",
  slowDescription: "Your payment method was submitted — refresh in a moment to see it applied.",
  failedTitle: "Unable to update payment method",
  failedDescription: "We could not start the payment update. Please try again.",
} as const
