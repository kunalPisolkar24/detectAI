import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { toChatMessage } from "@/features/chat/utils/to-chat-message"
import { getChatHistory } from "@/lib/users/client"
import { UsersServiceError } from "@/lib/users/errors"
import { withAuth } from "@/lib/users/session"

export async function GET(
  request: NextRequest,
  { params }: { params: Promise<{ chatId: string }> },
) {
  const { chatId } = await params
  return withAuth(
    request,
    async (sessionId) => {
      const cursor = request.nextUrl.searchParams.get("cursor") ?? undefined
      const limitParam = Number(request.nextUrl.searchParams.get("limit"))
      const limit =
        Number.isInteger(limitParam) && limitParam > 0 ? Math.min(limitParam, 200) : 50

      const response = await getChatHistory(sessionId, chatId, { cursor, limit })
      const messages = (response.messages ?? [])
        .map(toChatMessage)
        .filter((message) => message !== null)
        .reverse()

      return NextResponse.json({ messages, nextCursor: response.nextCursor })
    },
    {
      onUsersError: (error: UsersServiceError) => {
        if (error.code === "not_found") {
          return NextResponse.json({ error: "Chat not found." }, { status: 404 })
        }
        return null
      },
    },
  )
}
