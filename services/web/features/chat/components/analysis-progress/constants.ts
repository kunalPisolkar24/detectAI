import { Ban, TriangleAlert } from "lucide-react"

export const ERROR_CARD_CONFIG = {
  failed: { icon: TriangleAlert, title: "Analysis failed" },
  cancelled: { icon: Ban, title: "Analysis cancelled" },
} as const
