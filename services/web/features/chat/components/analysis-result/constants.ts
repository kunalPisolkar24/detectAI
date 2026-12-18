import { Flame, Zap } from "lucide-react"
import type { LucideIcon } from "lucide-react"

import type { ChatModel } from "@/features/chat/types"

export const MODEL_PRESENTATION: Record<
  ChatModel,
  { icon: LucideIcon; tone: "brand" | "purple" }
> = {
  spark: { icon: Zap, tone: "brand" },
  flare: { icon: Flame, tone: "purple" },
}
