import { describe, expect, it } from "bun:test"

import {
  COMPOSE_TEMPLATES,
  DEFAULT_ENV_VARS,
  filterTemplates,
  swapEnvVars,
  TEMPLATE_CATEGORIES,
  templateEnvVars,
} from "../components/services/create-service/templates"

describe("compose templates", () => {
  it("has unique ids, sensible categories and Uptime Kuma as the default", () => {
    const ids = COMPOSE_TEMPLATES.map((t) => t.id)
    expect(new Set(ids).size).toBe(ids.length)
    expect(new Set<string>(COMPOSE_TEMPLATES.map((t) => t.category))).toEqual(
      new Set(Object.keys(TEMPLATE_CATEGORIES))
    )
    expect(ids[0]).toBe("uptime-kuma")
  })

  it("filters by every word and by category", () => {
    const ids = (query: string, category: "business" | null = null) =>
      filterTemplates(COMPOSE_TEMPLATES, query, category).map((t) => t.id)
    expect(ids("")).toHaveLength(COMPOSE_TEMPLATES.length)
    expect(ids("  WordPress mariadb ")).toEqual(["wordpress"])
    expect(ids("whatsapp")).toEqual(["evolution-api", "chatwoot"])
    expect(ids("whatsapp", "business")).toEqual(["chatwoot"])
    expect(ids("no such app")).toEqual([])
  })

  for (const tmpl of COMPOSE_TEMPLATES) {
    it(`${tmpl.id} declares one port, publishes none and holds no password`, () => {
      const doc = Bun.YAML.parse(tmpl.content) as {
        services: Record<string, { expose?: string[]; ports?: string[] }>
      }
      const services = Object.values(doc.services)
      expect(services.flatMap((s) => s.expose ?? [])).toEqual([
        String(tmpl.port),
      ])
      expect(services.some((s) => s.ports)).toBe(false)

      // Every required variable is one the form generates, and the other way round.
      const required = [...tmpl.content.matchAll(/\$\{(\w+):\?/g)].map(
        (m) => m[1]
      )
      expect([...new Set(required)].sort()).toEqual([...tmpl.secrets].sort())
      for (const key of Object.keys(tmpl.secretLengths ?? {})) {
        expect(tmpl.secrets).toContain(key)
      }
      for (const [, image] of tmpl.content.matchAll(/image: (.*)/g)) {
        expect(image).toMatch(/:[\w.-]+$/)
        // Excalidraw publishes no other tag, and an old SearXNG stops working
        // as the search engines change.
        if (!["excalidraw", "searxng"].includes(tmpl.id)) {
          expect(image).not.toEndWith(":latest")
        }
      }
      for (const [, value] of tmpl.content.matchAll(/PASSWORD: (.*)/g)) {
        expect(value).toStartWith("${")
      }
    })
  }

  it("generates different passwords every time", () => {
    const wordpress = COMPOSE_TEMPLATES.find((t) => t.id === "wordpress")!
    const values = [
      ...templateEnvVars(wordpress),
      ...templateEnvVars(wordpress),
    ].map((row) => row.value)
    expect(new Set(values).size).toBe(4)
    for (const value of values) expect(value).toMatch(/^[0-9a-f]{48}$/)
  })

  it("makes a key as long as the app needs", () => {
    const firefly = COMPOSE_TEMPLATES.find((t) => t.id === "firefly-iii")!
    const lengths = templateEnvVars(firefly).map((r) => [r.key, r.value.length])
    expect(Object.fromEntries(lengths)).toEqual({
      DB_PASSWORD: 48,
      FIREFLY_KEY: 32,
    })
  })

  it("swaps the filled-in variables and keeps the operator's own", () => {
    const own = { key: "TZ", value: "Asia/Jakarta" }
    const secret = { key: "DB_PASSWORD", value: "x" }
    const inTemplate = swapEnvVars(
      [...DEFAULT_ENV_VARS, own],
      ["PORT", "NODE_ENV"],
      [secret]
    )
    expect(inTemplate).toEqual([secret, own])
    expect(swapEnvVars(inTemplate, ["DB_PASSWORD"], DEFAULT_ENV_VARS)).toEqual([
      ...DEFAULT_ENV_VARS,
      own,
    ])
  })
})
