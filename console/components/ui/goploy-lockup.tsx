import { cn } from "@/lib/utils"

/**
 * The official GoPloy lockup (mark plus wordmark), the same artwork as
 * docs/logo in the README. Two files swap with the theme.
 */
export function GoPloyLockup({
  className,
  height = 28,
}: {
  className?: string
  height?: number
}) {
  const width = Math.round((height * 1137) / 390)
  return (
    <>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        src="/images/goploy-lockup-light.png"
        alt="GoPloy"
        width={width}
        height={height}
        className={cn("shrink-0 dark:hidden", className)}
      />
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        src="/images/goploy-lockup-dark.png"
        alt=""
        aria-hidden="true"
        width={width}
        height={height}
        className={cn("hidden shrink-0 dark:block", className)}
      />
    </>
  )
}
