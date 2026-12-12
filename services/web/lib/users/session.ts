import { NextResponse } from "next/server"
import { getToken } from "next-auth/jwt"

import { env } from "@/lib/config/env"
import { UsersServiceError } from "@/lib/users/client"

function unauthorized(): NextResponse {
  return NextResponse.json({ error: "Unauthorized" }, { status: 401 })
}

async function readSessionId(request: Request): Promise<string | null> {
  const token = await getToken({ req: request, secret: env.auth.secret })
  return typeof token?.sessionId === "string" ? token.sessionId : null
}

export async function withAuth(
  request: Request,
  handler: (sessionId: string) => Promise<Response>,
  options?: { onUsersError?: (error: UsersServiceError) => Response | null },
): Promise<Response> {
  const sessionId = await readSessionId(request)
  if (!sessionId) return unauthorized()

  try {
    return await handler(sessionId)
  } catch (error) {
    if (error instanceof UsersServiceError) {
      // verification_failed also arrives as unauthenticated with an
      // oauth-error meta; only a bare unauthenticated means the users
      // session itself is gone.
      if (error.code === "unauthenticated" && !error.oauthError) return unauthorized()
      const mapped = options?.onUsersError?.(error)
      if (mapped) return mapped
      console.error("users service call failed", error)
      return NextResponse.json({ error: "Bad Gateway" }, { status: 502 })
    }
    if (error instanceof TypeError) {
      console.error("users service unreachable", error)
      return NextResponse.json({ error: "Bad Gateway" }, { status: 502 })
    }
    throw error
  }
}
