"use client"

import { useCallback, useEffect, useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { useTheme } from "next-themes"

import { toast } from "@/components/ui/toast"
import type { BillingCycle } from "@/features/landing/types"
import { useMe } from "@/features/settings/hooks/use-me"
import { PREMIUM_PLAN_ID, UPGRADE_TEXT } from "@/features/upgrade/constants"
import type { UsePaddleCheckoutOptions } from "@/features/upgrade/hooks/types"
import { useSubscription } from "@/features/upgrade/hooks/use-subscription"
import { pollUntilEntitled } from "@/features/upgrade/services/activation-polling"
import {
  initPaddle,
  openPaddleCheckout,
  registerCheckoutHandlers,
} from "@/features/upgrade/services/paddle"
import type { CheckoutStatus } from "@/features/upgrade/types"
import { isEntitled } from "@/features/upgrade/utils/is-entitled"
import { publicEnv } from "@/lib/config/public-env"

export function usePaddleCheckout({ onActivated }: UsePaddleCheckoutOptions) {
  const queryClient = useQueryClient()
  const { resolvedTheme } = useTheme()
  const { data: me } = useMe()
  const { refetch: refetchSubscription } = useSubscription()
  const [status, setStatus] = useState<CheckoutStatus>(() =>
    publicEnv.paddle.isConfigured ? "initializing" : "unconfigured",
  )
  const activatingRef = useRef(false)
  const onActivatedRef = useRef(onActivated)

  useEffect(() => {
    onActivatedRef.current = onActivated
  }, [onActivated])

  useEffect(() => {
    if (!publicEnv.paddle.isConfigured) return

    let cancelled = false
    initPaddle()
      .then((paddle) => {
        if (cancelled) return
        if (paddle) {
          setStatus("ready")
        } else {
          setStatus("unconfigured")
          toast.add({
            title: UPGRADE_TEXT.checkoutLoadErrorTitle,
            description: UPGRADE_TEXT.checkoutLoadErrorDescription,
            type: "error",
          })
        }
      })
      .catch(() => {
        if (cancelled) return
        setStatus("unconfigured")
        toast.add({
          title: UPGRADE_TEXT.checkoutLoadErrorTitle,
          description: UPGRADE_TEXT.checkoutLoadErrorDescription,
          type: "error",
        })
      })

    return () => {
      cancelled = true
    }
  }, [])

  const activate = useCallback(async () => {
    setStatus("activating")

    const entitled = await pollUntilEntitled(async () => {
      const result = await refetchSubscription()
      return isEntitled(result.data ?? null)
    })
    if (!entitled) throw new Error("activation-timeout")

    await queryClient.invalidateQueries({ queryKey: ["usage"] })
    await queryClient.invalidateQueries({ queryKey: ["subscription"] })
    onActivatedRef.current()
  }, [queryClient, refetchSubscription])

  useEffect(() => {
    registerCheckoutHandlers({
      onCompleted: () => {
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
          },
          () => {
            activatingRef.current = false
            setStatus("ready")
          },
        )
      },
      onClosed: () => {
        if (activatingRef.current) return
        setStatus("ready")
      },
    })
  }, [activate])

  const openCheckout = useCallback(
    async (planId: string, billingCycle: BillingCycle) => {
      if (planId !== PREMIUM_PLAN_ID || !me?.email || !me?.id) return

      const opened = await openPaddleCheckout({
        priceId: publicEnv.paddle.priceIds[billingCycle],
        email: me.email,
        userId: me.id,
        theme: resolvedTheme === "dark" ? "dark" : "light",
      })
      if (!opened) {
        toast.add({
          title: UPGRADE_TEXT.checkoutLoadErrorTitle,
          description: UPGRADE_TEXT.checkoutLoadErrorDescription,
          type: "error",
        })
      }
    },
    [me, resolvedTheme],
  )

  const effectiveStatus: CheckoutStatus =
    status === "ready" && !me ? "initializing" : status

  return { status: effectiveStatus, openCheckout }
}
