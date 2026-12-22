import { describe, expect, it } from "bun:test"

import {
  COMPOSE_TEMPLATES,
  DEFAULT_ENV_VARS,
  swapEnvVars,
  templateEnvVars,
} from "../components/services/create-service/templates"

describe("compose templates", () => {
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
