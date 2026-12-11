import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { logoutAll } from "@/lib/users/client"
import { isPreviewSession, withAuth } from "@/lib/users/session"

export function POST(request: NextRequest) {
  return withAuth(request, async (sessionId) => {
    if (isPreviewSession(sessionId)) return NextResponse.json({ ok: true })
    await logoutAll(sessionId)
    return NextResponse.json({ ok: true })
  })
}
