import { EmptyStateBadge } from "./empty-state-badge"
import { EmptyStateHeading } from "./empty-state-heading"
import { FeatureHighlights } from "./feature-highlights"
import { ModelCards } from "./model-cards"
import { Reveal } from "./reveal"

export function ChatEmptyState() {
  return (
    <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden px-4 py-10 sm:px-6">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-20 flex justify-center sm:top-28"
      >
        <div className="size-72 rounded-full bg-blue-500/30 blur-3xl dark:bg-blue-500/35 sm:size-96" />
        <div className="-ml-16 size-72 rounded-full bg-purple-500/30 blur-3xl dark:bg-purple-500/35 sm:size-96" />
      </div>
      <div className="relative flex w-full max-w-xl flex-col items-center text-center">
        <Reveal className="flex flex-col items-center gap-4 sm:gap-5">
          <EmptyStateBadge />
          <EmptyStateHeading />
        </Reveal>
        <Reveal delay={0.16} className="mt-8 flex w-full justify-center sm:mt-10">
          <ModelCards />
        </Reveal>
        <Reveal delay={0.24} className="mt-6">
          <FeatureHighlights />
        </Reveal>
      </div>
    </div>
  )
}
