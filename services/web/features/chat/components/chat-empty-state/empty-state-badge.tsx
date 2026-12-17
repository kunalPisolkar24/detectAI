import { ScanSearch } from "lucide-react"

export function EmptyStateBadge() {
  return (
    <span className="inline-flex size-14 items-center justify-center rounded-2xl border border-blue-500/20 bg-gradient-to-b from-blue-500/25 to-blue-500/10 text-blue-700 shadow-lg shadow-blue-500/20 dark:border-blue-500/30 dark:from-blue-500/30 dark:to-blue-500/15 dark:text-blue-300">
      <ScanSearch className="size-7" aria-hidden="true" />
    </span>
  )
}
