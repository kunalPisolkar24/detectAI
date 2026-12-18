import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { listChats } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

export async function GET(request: NextRequest) {
  return withAuth(request, async (sessionId) => {
    const chats = await listChats(sessionId)
    return NextResponse.json({ chats })
  })
}
