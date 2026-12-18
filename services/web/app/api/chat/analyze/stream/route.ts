import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

import { MAX_TEXT_LENGTH, MIN_TEXT_LENGTH } from "@/features/chat/constants"
import type { AnalysisStreamEvent } from "@/features/chat/services/types"
import { toAnalysisResult } from "@/features/chat/utils/to-analysis-result"
import { analyzeDocument } from "@/lib/users/client"
import { withAuth } from "@/lib/users/session"

const UNAVAILABLE_MESSAGE = "Analysis is temporarily unavailable. Please try again later."

function isAbortError(error: unknown): boolean {
  return (
    (error instanceof DOMException && error.name === "AbortError") ||
    (typeof error === "object" &&
      error !== null &&
      "name" in error &&
      (error as { name?: unknown }).name === "AbortError")
  )
}

function isChatModel(value: unknown): value is "spark" | "flare" {
  return value === "spark" || value === "flare"
}

export async function POST(request: NextRequest) {
  return withAuth(request, async (sessionId) => {
    const payload: unknown = await request.json().catch(() => null)
    if (
      payload === null ||
      typeof payload !== "object" ||
      !("text" in payload) ||
      typeof payload.text !== "string" ||
      !("model" in payload) ||
      !isChatModel(payload.model)
    ) {
      return NextResponse.json({ error: "A text and model payload is required." }, { status: 400 })
    }

    const { text, model } = payload
    if (text.length < MIN_TEXT_LENGTH) {
      return NextResponse.json(
        { error: `Text is too short. Use at least ${MIN_TEXT_LENGTH} characters.` },
        { status: 400 },
      )
    }
    if (text.length > MAX_TEXT_LENGTH) {
      return NextResponse.json(
        { error: `Text is too large. Use at most ${MAX_TEXT_LENGTH} characters.` },
        { status: 413 },
      )
    }

    const encoder = new TextEncoder()
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        const send = (event: AnalysisStreamEvent) => {
          controller.enqueue(encoder.encode(`${JSON.stringify(event)}\n`))
        }

        void (async () => {
          try {
            for await (const event of analyzeDocument(
              sessionId,
              { text, modelId: model },
              request.signal,
            )) {
              if (request.signal.aborted) return
              if ("started" in event) {
                send({
                  type: "started",
                  totalChars: event.started.totalChars ?? text.length,
                  totalChunks: event.started.totalChunks ?? 0,
                })
              } else if ("progress" in event) {
                send({
                  type: "progress",
                  processedChunks: event.progress.processedChunks ?? 0,
                  totalChunks: event.progress.totalChunks ?? 0,
                })
              } else {
                send({ type: "final", result: toAnalysisResult(event.result) })
              }
            }
          } catch (error) {
            if (request.signal.aborted || isAbortError(error)) return
            console.error("analysis stream failed", error)
            send({
              type: "error",
              message: error instanceof Error ? error.message : UNAVAILABLE_MESSAGE,
            })
          } finally {
            controller.close()
          }
        })()
      },
    })

    return new Response(stream, {
      headers: {
        "Content-Type": "application/x-ndjson",
        "Cache-Control": "no-cache",
      },
    })
  })
}
