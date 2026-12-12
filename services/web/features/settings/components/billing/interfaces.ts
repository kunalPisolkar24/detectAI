import type { Usage } from "@/lib/users/types"

export interface UsageStatsProps {
  usage: Usage
}

export interface PlanCardProps {
  usage: Usage
  onUpgrade: () => void
}
