export const LOGOUT_ENDPOINTS = {
  logout: "/api/session/logout",
  logoutAll: "/api/session/logout-all",
} as const

export const LOGOUT_ERROR = "Unable to sign out. Please try again."

export const INVOICE_DOWNLOAD_ERROR = "Unable to download that invoice. Please try again."
