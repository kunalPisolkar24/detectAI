import { CancelSquareIcon } from "@hugeicons/core-free-icons"
import { HugeiconsIcon } from "@hugeicons/react"
import { cn } from "cn"
import type { ComponentProps } from "react"

type ErrorPillProps = ComponentProps<"span">

export function ErrorPill({ className, children, ...props }: ErrorPillProps) {
  return (
    <span
      role="alert"
      className={cn(
        "mx-auto flex w-full max-w-full items-center justify-center gap-2 rounded-md border border-destructive/20 bg-destructive/10 px-3 py-2 text-center text-sm font-medium text-destructive break-words sm:w-fit dark:border-red-400/30 dark:bg-red-400/10 dark:text-red-400",
        className,
      )}
      {...props}
    >
      <HugeiconsIcon
        icon={CancelSquareIcon}
        size={16}
        className="size-4 shrink-0 text-destructive dark:text-red-400"
        aria-hidden="true"
      />
      <span className="whitespace-pre-line">{children}</span>
    </span>
  )
}
