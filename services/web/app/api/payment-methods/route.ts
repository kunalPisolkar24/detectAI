import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { publicEnv } from "@/lib/config/public-env"
import { getUpdatePaymentMethodTransaction, listPaymentMethods } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

export async function GET(request: NextRequest) {
  return withAuth(request, async (sessionId) => {
    const paymentMethods = await listPaymentMethods(sessionId, publicEnv.paddle.environment)
    return NextResponse.json({ paymentMethods })
  })
}

export async function POST(request: NextRequest) {
  return withAuth(request, async (sessionId) => {
    const transactionId = await getUpdatePaymentMethodTransaction(sessionId)
    if (!transactionId) {
      return NextResponse.json({ error: "Bad Gateway" }, { status: 502 })
    }
    return NextResponse.json({ transactionId })
  })
}
