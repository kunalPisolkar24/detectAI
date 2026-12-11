import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { getMe } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

export async function GET(request: NextRequest) {
  return withAuth(request, async (sessionId) => {
    const user = await getMe(sessionId)
    const name =
      user.name?.trim() ||
      [user.firstName, user.lastName].filter(Boolean).join(" ").trim() ||
      user.email

    return NextResponse.json({
      user: {
        id: user.id,
        name,
        firstName: user.firstName ?? "",
        lastName: user.lastName ?? "",
        email: user.email,
        image: user.image ?? null,
        createdAt: user.createdAt ?? null,
        emailVerified: user.emailVerified ?? false,
      },
    })
  })
}
