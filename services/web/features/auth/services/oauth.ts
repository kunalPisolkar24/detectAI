import { fail, linkErrorKey, oauthServiceFailure } from "@/features/auth/services/errors"
import {
  toAuthenticatedUser,
  type AuthenticatedUser,
  type LinkOAuthResult,
  type OAuthAccount,
} from "@/features/auth/services/types"
import {
  linkOAuthAccount as linkOAuthAccountRpc,
  oauthSignIn,
  type ClientInfo,
  type OAuthSignInInput,
} from "@/lib/users/client"

function oauthInputFromAccount(account: OAuthAccount): OAuthSignInInput | null {
  return account.provider === "google" && account.id_token
    ? { provider: "google", idToken: account.id_token }
    : account.provider === "github" && account.access_token
      ? { provider: "github", accessToken: account.access_token }
      : null
}

// Links the provider account to the already signed-in users session. Unlike
// authenticateOAuth this never creates a new users session.
export async function linkOAuthAccount(
  account: OAuthAccount,
  sessionId: string,
): Promise<LinkOAuthResult> {
  const input = oauthInputFromAccount(account)
  if (!input) return { ok: false, key: "verification_failed" }

  try {
    const accounts = await linkOAuthAccountRpc(sessionId, input)
    return { ok: true, accounts }
  } catch (error) {
    return { ok: false, key: linkErrorKey(error) }
  }
}

export async function authenticateOAuth(
  account: OAuthAccount,
  clientInfo?: ClientInfo,
): Promise<AuthenticatedUser> {
  const input = oauthInputFromAccount(account)
  if (!input) fail("verification_failed")

  const session = await oauthSignIn(input, clientInfo).catch(oauthServiceFailure)
  return toAuthenticatedUser(session, session.user.email)
}
