"use client"

import { useCallback, useEffect, useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"

import { toast } from "@/components/ui/toast"
import { UPGRADE_TEXT } from "@/features/upgrade/constants"
import type { UseCheckoutActivationOptions } from "@/features/upgrade/hooks/interfaces"
import { useSubscription } from "@/features/upgrade/hooks/use-subscription"
import { pollUntilEntitled } from "@/features/upgrade/services/activation-polling"
import { isEntitled } from "@/features/upgrade/utils/is-entitled"

export function useCheckoutActivation({ onActivated }: UseCheckoutActivationOptions) {
  const queryClient = useQueryClient()
  const { refetch: refetchSubscription } = useSubscription({ enabled: false })
  const [isActivating, setIsActivating] = useState(false)
  const activatingRef = useRef(false)
  const onActivatedRef = useRef(onActivated)

  useEffect(() => {
    onActivatedRef.current = onActivated
  }, [onActivated])

  const activate = useCallback(async () => {
    setIsActivating(true)

    const entitled = await pollUntilEntitled(async () => {
      const result = await refetchSubscription()
      return isEntitled(result.data ?? null)
    })
    if (!entitled) throw new Error("activation-timeout")

    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["usage"] }),
      queryClient.invalidateQueries({ queryKey: ["subscription"] }),
    ])
    onActivatedRef.current()
  }, [queryClient, refetchSubscription])

  const handleCheckoutCompleted = useCallback(() => {
    if (activatingRef.current) return
    activatingRef.current = true

    const activation = activate()
    const tracked = toast.promise(activation, {
      loading: {
        title: UPGRADE_TEXT.activationStartedTitle,
        description: UPGRADE_TEXT.activationStartedDescription,
        type: "loading",
      },
      success: {
        title: UPGRADE_TEXT.activationSuccessTitle,
        description: UPGRADE_TEXT.activationSuccessDescription,
        type: "success",
      },
      error: {
        title: UPGRADE_TEXT.activationSlowTitle,
        description: UPGRADE_TEXT.activationSlowDescription,
        type: "warning",
      },
    })
    void tracked.catch(() => undefined)
    void activation.then(
      () => {
        activatingRef.current = false
        setIsActivating(false)
      },
      () => {
        activatingRef.current = false
        setIsActivating(false)
      },
    )
  }, [activate])

  const handleCheckoutClosed = useCallback(() => {
    if (activatingRef.current) return
    setIsActivating(false)
  }, [])

  return { handleCheckoutCompleted, handleCheckoutClosed, isActivating }
}
