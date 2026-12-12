import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { ProfileFormSchema } from "@/features/settings/schemas/profile-form"
import { getMe, updateProfile, type UsersServiceUser } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

function toProfileView(user: UsersServiceUser) {
  const name =
    user.name?.trim() ||
    [user.firstName, user.lastName].filter(Boolean).join(" ").trim() ||
    user.email

  return {
    id: user.id,
    name,
    firstName: user.firstName ?? "",
    lastName: user.lastName ?? "",
    email: user.email,
    image: user.image ?? null,
    createdAt: user.createdAt ?? null,
    emailVerified: user.emailVerified ?? false,
  }
}

export async function GET(request: NextRequest) {
  return withAuth(request, async (sessionId) => {
    const user = await getMe(sessionId)
    return NextResponse.json({ user: toProfileView(user) })
  })
}

export async function PATCH(request: NextRequest) {
  const parsed = ProfileFormSchema.safeParse(await request.json().catch(() => null))
  if (!parsed.success) {
    return NextResponse.json({ error: "invalid_argument" }, { status: 400 })
  }

  return withAuth(
    request,
    async (sessionId) => {
      const user = await updateProfile(sessionId, parsed.data)
      return NextResponse.json({ user: toProfileView(user) })
    },
    {
      onUsersError: (error) =>
        error.code === "invalid_argument"
          ? NextResponse.json({ error: "invalid_argument" }, { status: 400 })
          : null,
    },
  )
}
