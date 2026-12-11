import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { auth } from "@/auth"
import { isPreview } from "@/lib/config/env"
import { getUsage } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

export async function GET(request: NextRequest) {
  if (isPreview) {
    const session = await auth()
    if (!session?.user) return NextResponse.json({ error: "Unauthorized" }, { status: 401 })

    return NextResponse.json({
      usage: {
        dailyCount: 0,
        totalCount: 0,
        remaining: 100,
        dailyLimit: 100,
        premium: false,
      },
    })
  }

  return withAuth(request, async (sessionId) => {
    const usage = await getUsage(sessionId)
    return NextResponse.json({ usage })
  })
}
