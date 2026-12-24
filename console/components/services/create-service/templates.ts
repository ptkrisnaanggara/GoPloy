import type { EnvVarRow } from "@/lib/create-service"

import { ai } from "./catalog/ai"
import { analytics } from "./catalog/analytics"
import { automation } from "./catalog/automation"
import { business } from "./catalog/business"
import { databases } from "./catalog/databases"
import { development } from "./catalog/development"
import { finance } from "./catalog/finance"
import { home } from "./catalog/home"
import { knowledge } from "./catalog/knowledge"
import { media } from "./catalog/media"
import { monitoring } from "./catalog/monitoring"
import { projects } from "./catalog/projects"
import { security } from "./catalog/security"
import { tools } from "./catalog/tools"
import { websites } from "./catalog/websites"

export const TEMPLATE_CATEGORIES = {
  websites: "Websites",
  analytics: "Analytics",
  automation: "Automation",
  ai: "AI",
  knowledge: "Notes & docs",
  projects: "Projects & chat",
  business: "Business",
  finance: "Finance",
  media: "Files & media",
  home: "Home",
  tools: "Tools",
  monitoring: "Monitoring",
  security: "Security",
  development: "Development",
  databases: "Databases",
} as const

export type TemplateCategory = keyof typeof TEMPLATE_CATEGORIES

export interface ComposeTemplate {
  id: string
  title: string
  description: string
  category: TemplateCategory
  /** Port the web service listens on; `expose` in the YAML declares the same one. */
  port: number
  /** Variables filled with a new random value for every service. */
  secrets: string[]
  /** Number of characters, for the apps that need an exact or a longer key. */
  secretLengths?: Record<string, number>
  /** What the operator has to know before the first visit. */
  note: string
  content: string
}

// Only the web service declares a port (`expose`): the server routes domains to
// it, and nothing is published on the node itself.
export const COMPOSE_TEMPLATES: ComposeTemplate[] = [
  ...monitoring,
  ...websites,
  ...analytics,
  ...automation,
  ...ai,
  ...knowledge,
  ...projects,
  ...business,
  ...finance,
  ...media,
  ...home,
  ...tools,
  ...security,
  ...development,
  ...databases,
]

/** Those that contain every word of the query, in the category if one is set. */
export function filterTemplates(
  templates: ComposeTemplate[],
  query: string,
  category: TemplateCategory | null
): ComposeTemplate[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return templates.filter((t) => {
    if (category && t.category !== category) return false
    const text =
      `${t.id} ${t.title} ${t.description} ${TEMPLATE_CATEGORIES[t.category]}`.toLowerCase()
    return words.every((word) => text.includes(word))
  })
}

export const DEFAULT_ENV_VARS: EnvVarRow[] = [
  { key: "PORT", value: "8080" },
  { key: "NODE_ENV", value: "production" },
]

// Random hex, so the value needs no quoting in .env or in a URL. The default is
// 192 bits.
export function randomSecret(length = 48): string {
  const bytes = crypto.getRandomValues(new Uint8Array(Math.ceil(length / 2)))
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0"))
    .join("")
    .slice(0, length)
}

export function templateEnvVars(template: ComposeTemplate): EnvVarRow[] {
  return template.secrets.map((key) => ({
    key,
    value: randomSecret(template.secretLengths?.[key]),
  }))
}

// Replaces the rows one source filled in with those of the next one, and keeps
// every other row the operator added.
export function swapEnvVars(
  rows: EnvVarRow[],
  previousKeys: string[],
  next: EnvVarRow[]
): EnvVarRow[] {
  const nextKeys = next.map((row) => row.key)
  return [
    ...next,
    ...rows.filter(
      (row) => !previousKeys.includes(row.key) && !nextKeys.includes(row.key)
    ),
  ]
}
