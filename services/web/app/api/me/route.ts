import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { auth } from "@/auth"
import { isPreview } from "@/lib/config/env"
import { getMe } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

function splitName(name: string, email: string): { firstName: string; lastName: string } {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length > 0) {
    return { firstName: parts[0], lastName: parts.slice(1).join(" ") }
  }
  const local = email.split("@")[0] ?? ""
  return { firstName: local, lastName: "" }
}

export async function GET(request: NextRequest) {
  if (isPreview) {
    const session = await auth()
    if (!session?.user) return NextResponse.json({ error: "Unauthorized" }, { status: 401 })

    const name = session.user.name ?? session.user.email ?? ""
    const email = session.user.email ?? ""
    const { firstName, lastName } = splitName(name, email)

    return NextResponse.json({
      user: {
        id: session.user.id,
        name,
        firstName,
        lastName,
        email,
        image: session.user.image ?? null,
        createdAt: null,
        emailVerified: false,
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
