import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { revokeSession } from "@/lib/users/client"
import { isPreviewSession, withAuth } from "@/lib/users/session"

export async function POST(request: NextRequest) {
  const body = (await request.json().catch(() => null)) as { sessionId?: unknown } | null
  const targetSessionId = typeof body?.sessionId === "string" ? body.sessionId : ""

  return withAuth(request, async (sessionId) => {
    if (!targetSessionId) {
      return NextResponse.json({ error: "sessionId is required" }, { status: 400 })
    }
    if (isPreviewSession(sessionId)) return NextResponse.json({ ok: true })

    await revokeSession(sessionId, targetSessionId)
    return NextResponse.json({ ok: true })
  })
}
