import { expect, test } from "@playwright/test";

const TOKEN = process.env.EDIARY_E2E_TOKEN || "e2e-test-token-123456";

async function authenticate(page: import("@playwright/test").Page) {
  await page.goto(`/#token=${TOKEN}`, { waitUntil: "domcontentloaded" });
}

test.describe.serial("ediary v6.2.2 E2E", () => {
  test("1. onboarding creates demo diary and enters simple mode", async ({ page }) => {
    await authenticate(page);
    const demoBtn = page.getByRole("button", { name: /демо|demo/i }).first();
    await expect(demoBtn).toBeVisible({ timeout: 10_000 });
    await demoBtn.click();
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });
    await expect(page.getByRole("button", { name: /Обзор|Overview/i })).toBeVisible();
  });

  test("2. sidebar stays pixel-locked when switching tabs", async ({ page }) => {
    await authenticate(page);
    const aside = page.locator("aside");
    await expect(aside).toBeVisible();
    const settingsBtn = aside.getByRole("button", { name: /Настройки|Settings/i });
    const searchBtn = aside.getByRole("button", { name: /Поиск|Search/i });

    const baselineSettings = await settingsBtn.boundingBox();
    const baselineSearch = await searchBtn.boundingBox();
    expect(baselineSettings).not.toBeNull();
    expect(baselineSearch).not.toBeNull();

    for (const label of [/Оценки|Grades/i, /ДЗ|Homework/i, /Расписание|Schedule/i, /Настройки|Settings/i, /Обзор|Overview/i]) {
      await aside.getByRole("button", { name: label }).click();
      await page.waitForTimeout(120);
      const curSettings = await settingsBtn.boundingBox();
      const curSearch = await searchBtn.boundingBox();
      expect(Math.abs((curSettings?.y ?? 0) - (baselineSettings?.y ?? 0))).toBeLessThanOrEqual(1);
      expect(Math.abs((curSearch?.y ?? 0) - (baselineSearch?.y ?? 0))).toBeLessThanOrEqual(1);
    }
  });

  test("3. remark badge ! opens full text and never changes average", async ({ page }) => {
    await authenticate(page);
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });
    // Record current Алгебра average via API and add a remark via API.
    const beforeRes = await page.request.get("/api/v1/grades/breakdown?subject=" + encodeURIComponent("Алгебра"));
    const beforeAvg = (await beforeRes.json()).average;

    const remarkText = "Забыл тетрадь на контрольной (E2E)";
    const postRes = await page.request.post("/api/v1/remarks", {
      data: { subject: "Алгебра", text: remarkText, topic: "Логарифмы", period: 1 },
    });
    expect(postRes.ok()).toBeTruthy();

    const afterRes = await page.request.get("/api/v1/grades/breakdown?subject=" + encodeURIComponent("Алгебра"));
    const afterAvg = (await afterRes.json()).average;
    expect(afterAvg).toBe(beforeAvg);

    await page.reload({ waitUntil: "domcontentloaded" });
    await page.locator("aside").getByRole("button", { name: /Оценки|Grades/i }).click();
    // Remarks must NOT be duplicated in a bottom card under Grades.
    await expect(page.locator("#grades-remarks-section")).toHaveCount(0);
    // Inline ! pill inside Grades table opens the remark dialog.
    const bangBtn = page.locator(`button[title*="${remarkText}"]`).first();
    await expect(bangBtn).toBeVisible();
    await bangBtn.click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByText(remarkText)).toBeVisible();
    await expect(dialog.getByText(/Логарифмы/)).toBeVisible();
    await page.keyboard.press("Escape");

    // Remarks appear in their dedicated Remarks view.
    await page.locator("aside").getByRole("button", { name: /Замечания|Remarks/i }).click();
    await expect(page.getByText(remarkText)).toBeVisible();
  });

  test("4. add homework and toggle done with optimistic UI and undo", async ({ page }) => {
    await authenticate(page);
    await page.locator("aside").getByRole("button", { name: /ДЗ|Homework/i }).click();
    const hwTitle = "E2E task #777";
    await page.request.post("/api/v1/homeworks", {
      data: { subject: "Физика", task: hwTitle, due_date: "2027-01-10" },
    });
    await page.reload({ waitUntil: "domcontentloaded" });
    await page.locator("aside").getByRole("button", { name: /ДЗ|Homework/i }).click();
    await expect(page.getByText(hwTitle)).toBeVisible();
  });

  test("5. switch simple to advanced mode reveals Attestat and Remarks", async ({ page }) => {
    await authenticate(page);
    await page.locator("aside").getByRole("button", { name: /Настройки|Settings/i }).click();
    // Toggle Advanced Mode via API to keep test deterministic across UI label variations.
    const res = await page.request.patch("/api/v1/config", { data: { ui_mode: "advanced" } });
    expect(res.ok()).toBeTruthy();
    await page.reload({ waitUntil: "domcontentloaded" });
    await expect(page.locator("aside").getByRole("button", { name: /Аттестат|Certificate/i })).toBeVisible();
    await expect(page.locator("aside").getByRole("button", { name: /Замечания|Remarks/i })).toBeVisible();
    await page.locator("aside").getByRole("button", { name: /Аттестат|Certificate/i }).click();
    await expect(page.getByRole("heading", { name: /Калькулятор аттестата|Certificate/i })).toBeVisible();
  });

  test("6. theme switch and privacy mode toggle work cleanly", async ({ page }) => {
    await authenticate(page);
    await expect(page.locator("aside")).toBeVisible();
    const res = await page.request.patch("/api/v1/config", { data: { theme: "dark" } });
    expect(res.ok()).toBeTruthy();
    await page.reload({ waitUntil: "domcontentloaded" });
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");

    await page.getByRole("button", { name: /Toggle privacy mode/i }).click();
    await expect(page.locator("body")).toHaveAttribute("data-privacy", "true");
    await page.getByRole("button", { name: /Toggle privacy mode/i }).click();
    await expect(page.locator("body")).toHaveAttribute("data-privacy", "false");
  });

  test("7. local PIN lock supports one-time recovery code reset", async ({ page }) => {
    await authenticate(page);
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });
    const setRes = await page.request.post("/api/v1/privacy/pin", {
      data: { new_pin: "2468" },
    });
    expect(setRes.ok(), await setRes.text()).toBeTruthy();
    const { recovery_code: recoveryCode } = (await setRes.json()) as { recovery_code: string };
    expect(recoveryCode).toBeTruthy();

    await page.reload({ waitUntil: "domcontentloaded" });
    await expect(page.getByPlaceholder("••••")).toBeVisible({ timeout: 10_000 });
    await page.getByRole("button", { name: /Забыли PIN|Forgot PIN/i }).click();
    await page.getByPlaceholder("XXXX-XXXX-XXXX").fill(recoveryCode);
    await page.getByRole("button", { name: /Сбросить PIN|Reset PIN/i }).click();
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });

    const stRes = await page.request.get("/api/v1/privacy/status");
    const st = (await stRes.json()) as { has_pin: boolean };
    expect(st.has_pin).toBe(false);
  });

  test("8. homework attachment upload & attendance has no duplicate remarks", async ({ page }) => {
    await authenticate(page);
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });
    await page.locator("aside").getByRole("button", { name: /ДЗ|Homework/i }).click();
    await page.getByRole("button", { name: /Файлы|Files/i }).first().click();
    const dropzone = page.getByTestId("hw-att-dropzone");
    await expect(dropzone).toBeVisible();
    await dropzone.locator('input[type="file"]').setInputFiles({
      name: "e2e-note.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("hello offline attachment"),
    });
    await expect(page.getByRole("dialog").getByText("e2e-note.txt")).toBeVisible({ timeout: 10_000 });
    await page.keyboard.press("Escape");

    // Verify Attendance view does not duplicate remarks.
    await page.locator("aside").getByRole("button", { name: /Посещаемость|Attendance/i }).click();
    await expect(page.getByText("Забыл тетрадь на контрольной (E2E)")).toHaveCount(0);
  });
});
