import { NextResponse } from "next/server"
import { getToken } from "next-auth/jwt"

import { env, isPreview } from "@/lib/config/env"
import { UsersServiceError } from "@/lib/users/client"

function unauthorized(): NextResponse {
  return NextResponse.json({ error: "Unauthorized" }, { status: 401 })
}

async function readSessionId(request: Request): Promise<string | null> {
  const token = await getToken({ req: request, secret: env.auth.secret })
  return typeof token?.sessionId === "string" ? token.sessionId : null
}

// Preview sessions never exist in the users service, so calls against them
// must not be forwarded there. The prefix check keeps this true even when a
// stale or mixed build disagrees with the server about the env type.
export function isPreviewSession(sessionId: string): boolean {
  return isPreview || sessionId.startsWith("preview:")
}

export async function withAuth(
  request: Request,
  handler: (sessionId: string) => Promise<Response>,
): Promise<Response> {
  const sessionId = await readSessionId(request)
  if (!sessionId) return unauthorized()

  try {
    return await handler(sessionId)
  } catch (error) {
    if (error instanceof UsersServiceError) {
      if (error.code === "unauthenticated") return unauthorized()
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
