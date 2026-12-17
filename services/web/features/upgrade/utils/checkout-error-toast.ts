import { toast } from "@/components/ui/toast"
import { UPGRADE_TEXT } from "@/features/upgrade/constants"

export function notifyCheckoutLoadError(): void {
  toast.add({
    title: UPGRADE_TEXT.checkoutLoadErrorTitle,
    description: UPGRADE_TEXT.checkoutLoadErrorDescription,
    type: "error",
  })
}
