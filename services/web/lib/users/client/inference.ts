import { INFERENCE_PROCEDURES } from "../constants"
import type { AnalyzeDocumentInput, InferenceAnalyzeEvent } from "../types"
import { client, toUsersServiceError } from "./transport"

export async function* analyzeDocument(
  sessionId: string,
  input: AnalyzeDocumentInput,
  signal?: AbortSignal,
): AsyncGenerator<InferenceAnalyzeEvent> {
  try {
    for await (const event of client.stream<InferenceAnalyzeEvent>(
      `${INFERENCE_PROCEDURES}/AnalyzeDocument`,
      { text: input.text, modelId: input.modelId },
      { "X-Session-Id": sessionId },
      signal,
    )) {
      yield event
    }
  } catch (error) {
    throw toUsersServiceError(error)
  }
}
