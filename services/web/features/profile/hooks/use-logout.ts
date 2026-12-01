"use client"

import { useMutation } from "@tanstack/react-query"
import { signOut } from "next-auth/react"

import { publicEnv } from "@/lib/config/public-env"

const LOGOUT_ENDPOINTS = {
  logout: "/api/session/logout",
  logoutAll: "/api/session/logout-all",
} as const

const LOGOUT_ERROR = "Unable to sign out. Please try again."

async function revoke(endpoint: string): Promise<void> {
  if (publicEnv.envType !== "preview") {
    const response = await fetch(endpoint, { method: "POST" })
    if (!response.ok) throw new Error(LOGOUT_ERROR)
  }
  await signOut({ callbackUrl: "/login" })
}

export function useLogout() {
  const logout = useMutation({ mutationFn: () => revoke(LOGOUT_ENDPOINTS.logout), retry: false })
  const logoutAll = useMutation({ mutationFn: () => revoke(LOGOUT_ENDPOINTS.logoutAll), retry: false })

  return {
    logout: logout.mutate,
    logoutAll: logoutAll.mutate,
    isPending: logout.isPending || logoutAll.isPending,
    errorMessage: (logout.error ?? logoutAll.error)?.message ?? null,
  }
}
