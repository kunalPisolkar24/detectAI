import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { auth } from "@/auth"
import { isPreview } from "@/lib/config/env"
import { getMe } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

export async function GET(request: NextRequest) {
  if (isPreview) {
    const session = await auth()
    if (!session?.user) return NextResponse.json({ error: "Unauthorized" }, { status: 401 })

    return NextResponse.json({
      user: {
        id: session.user.id,
        name: session.user.name ?? session.user.email ?? "",
        email: session.user.email ?? "",
        image: session.user.image ?? null,
      },
    })
  }

  return withAuth(request, async (sessionId) => {
    const user = await getMe(sessionId)
    const name =
      user.name?.trim() ||
      [user.firstName, user.lastName].filter(Boolean).join(" ").trim() ||
      user.email

    return NextResponse.json({
      user: { id: user.id, name, email: user.email, image: user.image ?? null },
    })
  })
}
