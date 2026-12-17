import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { env } from "@/lib/config/env"
import { withAuth } from "@/lib/users/session"

const UNAVAILABLE_MESSAGE =
  "Document parsing is temporarily unavailable. Please try again later."

function readStringField(payload: unknown, field: string): string | undefined {
  if (payload === null || typeof payload !== "object" || !(field in payload)) {
    return undefined
  }
  const value = payload[field as keyof typeof payload]
  return typeof value === "string" ? value : undefined
}

export async function POST(request: NextRequest) {
  return withAuth(request, async () => {
    const formData = await request.formData()
    const file = formData.get("file")

    if (!(file instanceof File)) {
      return NextResponse.json(
        { error: "A document file is required." },
        { status: 400 },
      )
    }

    const upstream = new FormData()
    upstream.append("file", file)

    let response: Response
    try {
      response = await fetch(`${env.documentParser.url}/api/v1/extract`, {
        method: "POST",
        headers: { "x-api-key": env.documentParser.apiKey },
        body: upstream,
      })
    } catch {
      return NextResponse.json({ error: UNAVAILABLE_MESSAGE }, { status: 502 })
    }

    const payload: unknown = await response.json().catch(() => null)

    if (!response.ok) {
      return NextResponse.json(
        { error: readStringField(payload, "detail") ?? UNAVAILABLE_MESSAGE },
        { status: response.status },
      )
    }

    return NextResponse.json({
      text: readStringField(payload, "text") ?? "",
      truncated:
        payload !== null &&
        typeof payload === "object" &&
        "truncated" in payload &&
        payload.truncated === true,
    })
  })
}
