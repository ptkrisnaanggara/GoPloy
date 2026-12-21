export const siteConfig = {
  name: process.env.NEXT_PUBLIC_APP_NAME || "GoPloy",
  description:
    "GoPloy - High-performance edge infrastructure and agent telemetry",
}

export type SiteConfig = typeof siteConfig
