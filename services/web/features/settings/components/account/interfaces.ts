import type { GoogleIcon } from "@hugeicons/core-free-icons"

import type { LinkedAccount, OAuthProvider } from "@/lib/users/client"

export interface LinkedAccountProvider {
  id: OAuthProvider
  label: string
  icon: typeof GoogleIcon
}

export interface LinkedAccountRowProps {
  provider: LinkedAccountProvider
  account?: LinkedAccount
  onConnect: (provider: OAuthProvider) => void
}
