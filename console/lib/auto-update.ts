/** "03:00 UTC (10:00 your time)" for a UTC hour, with the viewer's local hour when it differs. */
export function describeUtcHour(hour: number, now: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0")
  const utc = `${pad(hour)}:00 UTC`
  const at = new Date(
    Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate(), hour)
  )
  if (at.getHours() === hour && now.getTimezoneOffset() === 0) return utc
  return `${utc} (${pad(at.getHours())}:${pad(at.getMinutes())} your time)`
}
