import * as React from "react"

import { cn } from "@/lib/utils"

export interface GoPloyLogoProps extends React.SVGProps<SVGSVGElement> {
  title?: string
}

/**
 * The GoPloy mark: a deploy prompt inside a rounded container, with the status
 * dot fixed to the emerald telemetry-healthy color used by `telemetry-badge`
 * elsewhere in the design system. See DESIGN.md.
 */
export function GoPloyLogo({ className, title, ...props }: GoPloyLogoProps) {
  return (
    <svg
      role="img"
      viewBox="0 0 100 100"
      fill="none"
      className={cn("shrink-0", className)}
      {...props}
    >
      {title ? <title>{title}</title> : null}
      <rect
        x="7"
        y="7"
        width="86"
        height="86"
        rx="22"
        stroke="#ff552e"
        strokeWidth="9"
      />
      <polyline
        points="30,30 52,50 30,70"
        stroke="#ff552e"
        strokeWidth="10"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <line
        x1="58"
        y1="70"
        x2="64"
        y2="70"
        stroke="#ff552e"
        strokeWidth="10"
        strokeLinecap="round"
      />
      <circle cx="74" cy="30" r="8" fill="#10b981" />
    </svg>
  )
}
