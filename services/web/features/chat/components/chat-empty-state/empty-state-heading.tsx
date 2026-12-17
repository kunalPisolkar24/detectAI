import { GradientText } from "@/components/ui/gradient-text"

import { EMPTY_STATE_TEXT } from "./constants"

export function EmptyStateHeading() {
  return (
    <div className="flex flex-col items-center">
      <p className="text-[11px] font-bold uppercase tracking-widest text-muted-foreground">
        {EMPTY_STATE_TEXT.eyebrow}
      </p>
      <h1 className="mt-2 font-display text-5xl font-medium leading-tight tracking-wide text-foreground sm:text-6xl">
        {EMPTY_STATE_TEXT.titleStart}
        <span className="block">
          <GradientText tone="cool">{EMPTY_STATE_TEXT.titleEnd}</GradientText>
        </span>
      </h1>
      <p className="mt-3 max-w-md font-editorial text-sm leading-relaxed text-foreground sm:text-base">
        {EMPTY_STATE_TEXT.subtitle}
      </p>
    </div>
  )
}
