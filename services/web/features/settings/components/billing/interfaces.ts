import type { Usage } from "@/lib/users/client"

export interface UsageStatsProps {
  usage: Usage
}

export interface PlanCardProps {
  usage: Usage
  onUpgrade: () => void
}
