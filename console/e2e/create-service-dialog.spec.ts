import { expect, test } from "@playwright/test"

import { mockApi, MOCK_PROJECT } from "./fixtures/mock-api"

test.describe("Create Service dialog", () => {
  test.beforeEach(async ({ page }) => {
    await mockApi(page, { authenticated: true })
    await page.route(`**/api/v1/projects/${MOCK_PROJECT.id}`, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(MOCK_PROJECT),
      })
    )
    await page.goto(`/projects/${MOCK_PROJECT.id}`)
    await page
      .getByRole("button", { name: "Select service deployment type" })
      .click()
    await page.getByRole("menuitem", { name: /Container Image/i }).click()
  })

  test("one scrolling form with the three deploy types as tabs", async ({
    page,
  }) => {
    const dialog = page.getByRole("dialog")
    await expect(
      dialog.getByRole("tab", { name: "Container Image" })
    ).toHaveAttribute("aria-selected", "true")
    await expect(dialog.getByRole("button", { name: /^Next/ })).toHaveCount(0)

    await dialog.getByRole("tab", { name: "Compose" }).click()
    await expect(dialog.getByText("Create Docker Compose Stack")).toBeVisible()
    await dialog
      .getByRole("button", { name: "Deploy from Stack Template" })
      .click()
    await expect(dialog.getByText("Compose Stack Template")).toBeVisible()

    // Stack templates only exist for Compose.
    await dialog.getByRole("tab", { name: "Application" }).click()
    await expect(
      dialog.getByRole("button", { name: "Deploy from Stack Template" })
    ).toHaveCount(0)
    await expect(
      dialog.getByRole("button", { name: "Deploy from GitHub Account" })
    ).toBeVisible()
  })

  test("Advanced starts folded and opens itself on an error inside it", async ({
    page,
  }) => {
    const dialog = page.getByRole("dialog")
    await dialog
      .getByPlaceholder("vaultwarden/server:latest")
      .fill("nginx:alpine")
    await dialog.getByPlaceholder("e.g. auth-gateway").fill("web")

    const advanced = dialog.getByRole("button", { name: /^Advanced/ })
    await expect(advanced).toHaveAttribute("aria-expanded", "false")
    await expect(dialog.getByPlaceholder("KEY_NAME")).toHaveCount(0)

    await advanced.click()
    await dialog.getByPlaceholder("KEY_NAME").nth(1).fill("PORT")
    await advanced.click()
    await expect(advanced).toHaveAttribute("aria-expanded", "false")

    await dialog.locator('button[type="submit"]').click()
    await expect(advanced).toHaveAttribute("aria-expanded", "true")
    await expect(
      dialog.getByText("Duplicate environment variable key.")
    ).toBeVisible()
  })

  test("an image deploys without a connected GitHub account", async ({
    page,
  }) => {
    const dialog = page.getByRole("dialog")
    await dialog
      .getByPlaceholder("vaultwarden/server:latest")
      .fill("nginx:alpine")
    const create = page.waitForRequest(
      (req) => req.url().includes("/api/v1/services") && req.method() === "POST"
    )
    await dialog.locator('button[type="submit"]').click()
    const body = (await create).postDataJSON() as Record<string, unknown>
    expect(body.image).toBe("nginx:alpine")
    expect(body.name).toBe("nginx")
  })

  test("a template shows its file and deploys it with random passwords", async ({
    page,
  }) => {
    const dialog = page.getByRole("dialog")
    await dialog.getByRole("tab", { name: "Compose" }).click()
    await dialog
      .getByRole("button", { name: "Deploy from Stack Template" })
      .click()
    const file = dialog.getByRole("textbox", { name: "Compose file" })
    await expect(file).toHaveValue(/louislam\/uptime-kuma/)

    await dialog.getByRole("button", { name: "Finance", exact: true }).click()
    await expect(
      dialog.getByRole("button", { name: /^Firefly III/ })
    ).toBeVisible()
    await expect(dialog.getByRole("button", { name: /^WordPress/ })).toBeHidden()
    await dialog.getByRole("button", { name: "All", exact: true }).click()

    const search = dialog.getByRole("searchbox", { name: "Search templates" })
    await search.fill("blog own database")
    await search.press("Enter")
    await expect(dialog.getByText(/^1 of \d+ templates$/)).toBeVisible()

    await dialog.getByRole("button", { name: /^WordPress/ }).click()
    await expect(file).toHaveValue(/wordpress:/)
    await expect(dialog.getByPlaceholder("e.g. auth-gateway")).toHaveValue(
      "wordpress"
    )
    await file.fill((await file.inputValue()) + "# edited\n")

    const create = page.waitForRequest(
      (req) => req.url().includes("/api/v1/services") && req.method() === "POST"
    )
    const deploy = page.waitForRequest(/\/api\/v1\/services\/[^/]+\/deploy$/)
    await dialog.locator('button[type="submit"]').click()
    await deploy
    const body = (await create).postDataJSON() as Record<string, unknown>
    const env = body.environmentVars as Record<string, string>
    expect(body.repository).toBe("")
    expect(body.composeFile).toContain("# edited")
    expect(Object.keys(env).sort()).toEqual(["DB_PASSWORD", "DB_ROOT_PASSWORD"])
    expect(env.DB_PASSWORD).toMatch(/^[0-9a-f]{48}$/)
    expect(env.DB_ROOT_PASSWORD).not.toBe(env.DB_PASSWORD)
  })
})
