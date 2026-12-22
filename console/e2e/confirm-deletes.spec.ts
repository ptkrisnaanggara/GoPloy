import { expect, test, type Page } from "@playwright/test"

import { mockApi, MOCK_PROJECT, MOCK_SERVICE } from "./fixtures/mock-api"

/** Records every write to the service and answers DELETE with `deleteStatus`. */
async function recordWrites(page: Page, deleteStatus = 200) {
  const writes: string[] = []
  await page.route(`**/api/v1/projects/${MOCK_PROJECT.id}`, (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(MOCK_PROJECT),
    })
  )
  await page.route(`**/api/v1/services/${MOCK_SERVICE.id}`, (route, req) => {
    if (req.method() === "GET") return route.fallback()
    writes.push(req.method())
    const failed = req.method() === "DELETE" && deleteStatus !== 200
    return route.fulfill({
      status: failed ? deleteStatus : 200,
      contentType: "application/json",
      body: JSON.stringify(failed ? { error: "Node is offline" } : MOCK_SERVICE),
    })
  })
  return writes
}

test("a service card deletes only after the name is typed", async ({ page }) => {
  await mockApi(page, { authenticated: true })
  const writes = await recordWrites(page)
  await page.goto(`/projects/${MOCK_PROJECT.id}`)

  await page.getByTitle("Delete service").first().click()
  const dialog = page.getByRole("dialog")
  const confirm = dialog.getByRole("button", { name: "Delete service" })
  await expect(confirm).toBeDisabled()
  await dialog.getByRole("button", { name: "Cancel" }).click()
  await expect(dialog).toBeHidden()

  await page.getByTitle("Delete service").first().click()
  await dialog.getByRole("textbox").fill("something-else")
  await dialog.getByRole("textbox").press("Enter")
  await expect(confirm).toBeDisabled()
  expect(writes).toEqual([])

  await dialog.getByRole("textbox").fill(MOCK_SERVICE.name)
  await confirm.click()
  await expect(dialog).toBeHidden()
  expect(writes).toEqual(["DELETE"])
})

test("a failed delete keeps the dialog open and says why", async ({ page }) => {
  await mockApi(page, { authenticated: true })
  await recordWrites(page, 502)
  await page.goto(`/projects/${MOCK_PROJECT.id}`)

  await page.getByTitle("Delete service").first().click()
  const dialog = page.getByRole("dialog")
  await dialog.getByRole("textbox").fill(MOCK_SERVICE.name)
  await dialog.getByRole("button", { name: "Delete service" }).click()
  await expect(dialog.getByRole("alert")).toContainText("Node is offline")
})

test("a cron job is deleted only after confirming, on a phone too", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 700 })
  await mockApi(page, { authenticated: true })
  let deletes = 0
  await page.route(`**/api/v1/services/${MOCK_SERVICE.id}/crons**`, (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify([
        {
          id: "cron-1",
          serviceId: MOCK_SERVICE.id,
          name: "nightly-cleanup",
          schedule: "0 3 * * *",
          command: "bun run cleanup",
          enabled: true,
          createdAt: "2026-01-01T00:00:00Z",
          updatedAt: "2026-01-01T00:00:00Z",
        },
      ]),
    })
  )
  await page.route("**/crons/cron-1", (route, req) => {
    if (req.method() === "DELETE") deletes++
    return route.fulfill({ status: 200, contentType: "application/json", body: "{}" })
  })

  await page.goto(
    `/projects/${MOCK_PROJECT.id}/services/${MOCK_SERVICE.id}?tab=crons`
  )
  await page.getByRole("button", { name: /cron/i }).first().click()
  await page.getByTitle(/delete/i).first().click()

  const dialog = page.getByRole("dialog")
  await expect(dialog).toContainText("nightly-cleanup")
  const box = await dialog.boundingBox()
  expect(box!.x).toBeGreaterThanOrEqual(0)
  expect(box!.x + box!.width).toBeLessThanOrEqual(375)

  await page.keyboard.press("Escape")
  await expect(dialog).toBeHidden()
  expect(deletes).toBe(0)

  await page.getByTitle(/delete/i).first().click()
  await dialog.getByRole("button", { name: "Delete cron job" }).click()
  await expect(dialog).toBeHidden()
  expect(deletes).toBe(1)
})
