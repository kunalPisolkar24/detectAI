import type { GoogleIcon } from "@hugeicons/core-free-icons"

import type { LinkedAccount, OAuthProvider } from "@/lib/users/types"

export interface LinkedAccountProvider {
  id: OAuthProvider
  label: string
  icon: typeof GoogleIcon
}

export interface LinkedAccountRowProps {
  provider: LinkedAccountProvider
  account?: LinkedAccount
  connectingProvider: OAuthProvider | null
  onConnect: (provider: OAuthProvider) => void
}
