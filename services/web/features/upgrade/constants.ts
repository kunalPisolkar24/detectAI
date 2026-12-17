export const FREE_PLAN_ID = "spark"
export const PREMIUM_PLAN_ID = "flare"

export const CHAT_ROUTE = "/chat"

export const ACTIVATION_POLL_INTERVAL_MS = 2_000
export const ACTIVATION_POLL_TIMEOUT_MS = 60_000

export const UPGRADE_TEXT = {
  backLabel: "Back",
  loading: "Loading plans...",
  error: "Unable to load your current plan.",
  retry: "Try again",
  comingSoon: "Coming soon",
  comingSoonNote: "Checkout is coming soon. Your current plan stays active in the meantime.",
  loadingCheckout: "Loading checkout…",
  activating: "Activating Flare…",
  activationStartedTitle: "Activating your plan",
  activationStartedDescription: "Confirming your payment…",
  activationSuccessTitle: "Flare activated",
  activationSuccessDescription: "Welcome to Flare. Unlimited scans are now unlocked.",
  activationSlowTitle: "Still activating",
  activationSlowDescription: "Payment received — refresh in a moment to see Flare applied.",
  checkoutLoadErrorTitle: "Unable to load checkout",
  checkoutLoadErrorDescription: "The payment system could not be loaded. Please try again.",
} as const
