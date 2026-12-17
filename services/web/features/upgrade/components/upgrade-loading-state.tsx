import { UpgradeShell } from "@/features/upgrade/components/upgrade-shell"
import { UPGRADE_TEXT } from "@/features/upgrade/constants"

export function UpgradeLoadingState() {
  return (
    <UpgradeShell>
      <p className="text-sm text-muted-foreground">{UPGRADE_TEXT.loading}</p>
    </UpgradeShell>
  )
}
