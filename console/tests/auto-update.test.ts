import { describe, expect, test } from "bun:test"

import { describeUtcHour } from "@/lib/auto-update"

describe("describeUtcHour", () => {
  test("names the UTC hour and pads it", () => {
    expect(describeUtcHour(3)).toStartWith("03:00 UTC")
  })
  test("adds the viewer's local time when it differs", () => {
    const out = describeUtcHour(20)
    if (new Date().getTimezoneOffset() === 0) expect(out).toBe("20:00 UTC")
    else expect(out).toMatch(/^20:00 UTC \(\d{2}:\d{2} your time\)$/)
  })
})
