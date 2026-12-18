import type { MessageSubmission } from "@/features/chat/interfaces"

import { buildMockAnalysis } from "../utils/mock-analysis"
import type { AnalysisStreamEvent } from "./types"

const CHARS_PER_CHUNK = 300
const MAX_CHUNKS = 4
const START_DELAY_MS = 350
const CHUNK_DELAY_MS = 450

function abortError(): DOMException {
  return new DOMException("Analysis aborted", "AbortError")
}

function wait(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(abortError())
      return
    }

    const onAbort = () => {
      clearTimeout(timer)
      reject(abortError())
    }
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", onAbort)
      resolve()
    }, ms)

    signal.addEventListener("abort", onAbort, { once: true })
  })
}

export async function* streamAnalysis(
  submission: MessageSubmission,
  signal: AbortSignal
): AsyncGenerator<AnalysisStreamEvent> {
  const totalChunks = Math.min(
    MAX_CHUNKS,
    Math.max(1, Math.ceil(submission.text.length / CHARS_PER_CHUNK))
  )

  await wait(START_DELAY_MS, signal)
  yield { type: "started", totalChars: submission.text.length, totalChunks }

  for (let processedChunks = 1; processedChunks <= totalChunks; processedChunks += 1) {
    await wait(CHUNK_DELAY_MS, signal)
    yield { type: "progress", processedChunks, totalChunks }
  }

  yield { type: "final", result: buildMockAnalysis(submission.text, submission.model) }
}
