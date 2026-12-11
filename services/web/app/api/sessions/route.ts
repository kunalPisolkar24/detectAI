import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"
import { getToken } from "next-auth/jwt"

import { auth } from "@/auth"
import { env, isPreview } from "@/lib/config/env"
import { listSessions } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

export async function GET(request: NextRequest) {
  if (isPreview) {
    const session = await auth()
    if (!session?.user) return NextResponse.json({ error: "Unauthorized" }, { status: 401 })

    const token = await getToken({ req: request, secret: env.auth.secret })
    const sessionId = typeof token?.sessionId === "string" ? token.sessionId : "preview:current"
    const now = new Date().toISOString()

    return NextResponse.json({
      sessions: [
        {
          id: sessionId,
          createdAt: null,
          lastSeenAt: now,
          expiresAt: null,
          ipAddress: "",
          browser: "",
          browserVersion: "",
          os: "",
          deviceType: "",
          countryCode: "",
          city: "",
          current: true,
        },
      ],
    })
  }

  return withAuth(request, async (sessionId) => {
    const { sessions } = await listSessions(sessionId)
    return NextResponse.json({ sessions })
  })
}
