import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { getMe } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

export function GET(request: NextRequest) {
  return withAuth(request, async (accessToken) => {
    const user = await getMe(accessToken)
    const name =
      user.name?.trim() ||
      [user.firstName, user.lastName].filter(Boolean).join(" ").trim() ||
      user.email

    return NextResponse.json({
      user: { id: user.id, name, email: user.email, image: user.image ?? null },
    })
  })
}
