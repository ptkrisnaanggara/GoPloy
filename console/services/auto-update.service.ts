import { apiGet, apiPut } from "@/lib/api"

/** The daily automatic update and what its last attempt did. */
export interface AutoUpdateSettings {
  enabled: boolean
  /** UTC hour (0-23) in which an update may start. */
  hour: number
  lastAttemptAt?: string
  lastResult?: string
}

export async function getAutoUpdate(): Promise<AutoUpdateSettings> {
  return apiGet<AutoUpdateSettings>("/system/auto-update")
}

export async function setAutoUpdate(
  settings: Pick<AutoUpdateSettings, "enabled" | "hour">
): Promise<AutoUpdateSettings> {
  return apiPut<AutoUpdateSettings>("/system/auto-update", settings)
}
