import type { ActivationPollingOptions } from "@/features/upgrade/services/types"

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

export async function pollUntilEntitled(
  check: () => Promise<boolean>,
  options: ActivationPollingOptions = {},
): Promise<boolean> {
  const intervalMs = options.intervalMs ?? 2_000
  const deadline = Date.now() + (options.timeoutMs ?? 60_000)

  for (;;) {
    let entitled = false
    try {
      entitled = await check()
    } catch {
      entitled = false
    }
    if (entitled) return true
    if (Date.now() + intervalMs >= deadline) return false
    await sleep(intervalMs)
  }
}
