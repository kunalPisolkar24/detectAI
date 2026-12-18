import type { AnalysisStreamEvent, StreamAnalysisInput } from "./types"

const ANALYZE_STREAM_ENDPOINT = "/api/chat/analyze/stream"
const UNAVAILABLE_MESSAGE = "Analysis is temporarily unavailable. Please try again later."

const EVENT_TYPES = new Set(["accepted", "started", "progress", "final", "error"])

function parseStreamEvent(line: string): AnalysisStreamEvent | null {
  let parsed: unknown
  try {
    parsed = JSON.parse(line)
  } catch {
    return null
  }

  if (
    parsed === null ||
    typeof parsed !== "object" ||
    !("type" in parsed) ||
    typeof parsed.type !== "string" ||
    !EVENT_TYPES.has(parsed.type)
  ) {
    return null
  }

  return parsed as AnalysisStreamEvent
}

export async function* streamAnalysis(
  submission: StreamAnalysisInput,
  signal: AbortSignal,
): AsyncGenerator<AnalysisStreamEvent> {
  let response: Response
  try {
    response = await fetch(ANALYZE_STREAM_ENDPOINT, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        text: submission.text,
        model: submission.model,
        chatId: submission.chatId,
        userMessageId: submission.userMessageId,
        assistantMessageId: submission.assistantMessageId,
      }),
      signal,
    })
  } catch (error) {
    if (signal.aborted) throw error
    throw new Error(UNAVAILABLE_MESSAGE)
  }

  if (!response.ok) {
    const payload: unknown = await response.json().catch(() => null)
    const message =
      payload !== null &&
      typeof payload === "object" &&
      "error" in payload &&
      typeof payload.error === "string"
        ? payload.error
        : UNAVAILABLE_MESSAGE
    throw new Error(message)
  }

  if (!response.body) {
    throw new Error(UNAVAILABLE_MESSAGE)
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ""

  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break

      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split("\n")
      buffer = lines.pop() ?? ""

      for (const line of lines) {
        if (!line.trim()) continue
        const event = parseStreamEvent(line)
        if (event) yield event
      }
    }
  } finally {
    reader.releaseLock()
  }

  if (buffer.trim()) {
    const event = parseStreamEvent(buffer)
    if (event) yield event
  }
}
