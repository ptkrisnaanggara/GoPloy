"use client"

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import {
  getAutoUpdate,
  setAutoUpdate,
  type AutoUpdateSettings,
} from "@/services/auto-update.service"

const autoUpdateKey = ["auto-update"] as const

export function useAutoUpdate() {
  return useQuery({ queryKey: autoUpdateKey, queryFn: getAutoUpdate })
}

export function useSetAutoUpdate() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (s: Pick<AutoUpdateSettings, "enabled" | "hour">) =>
      setAutoUpdate(s),
    onSuccess: (s) => queryClient.setQueryData(autoUpdateKey, s),
  })
}
