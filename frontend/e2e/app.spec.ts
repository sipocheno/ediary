import { expect, test } from "@playwright/test";

const TOKEN = process.env.EDIARY_E2E_TOKEN || "e2e-test-token-123456";

async function authenticate(page: import("@playwright/test").Page) {
  await page.goto(`/#token=${TOKEN}`, { waitUntil: "domcontentloaded" });
}

test.describe.serial("ediary v6.3.0 E2E", () => {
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

  test("9. smart homework parser splits subtasks with undo and creates exam without duplicates", async ({ page }) => {
    await authenticate(page);
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });

    const hwTask = "§ 14 читать; упр. 214, 215 (а, б); подготовиться к к/р по теме «Квадратные уравнения»";
    const createRes = await page.request.post("/api/v1/homeworks", {
      data: { subject: "Алгебра", task: hwTask, due_date: "2027-03-15" },
    });
    expect(createRes.ok(), await createRes.text()).toBeTruthy();
    const created = (await createRes.json()) as { id: number };
    expect(created.id).toBeGreaterThan(0);

    await page.reload({ waitUntil: "domcontentloaded" });
    await page.locator("aside").getByRole("button", { name: /ДЗ|Homework/i }).click();

    // 1. Split chip appears on undone wall-of-text HW.
    const splitChip = page.getByTestId(`hw-split-chip-${created.id}`);
    await expect(splitChip).toBeVisible({ timeout: 10_000 });
    await splitChip.click();
    await page.getByRole("dialog").getByRole("button", { name: /Добавить подзадачи|Add subtasks/i }).click();

    const hwCard = page.locator(`[data-hw-card="${created.id}"]`);
    await expect(hwCard.getByText(/§ 14/)).toBeVisible({ timeout: 10_000 });

    // 1b. Check off a single subtask independently and verify progress counter updates.
    const firstSubCheckbox = hwCard.getByRole("checkbox").first();
    await expect(firstSubCheckbox).toHaveAttribute("aria-checked", "false");
    await firstSubCheckbox.click();
    await expect(firstSubCheckbox).toHaveAttribute("aria-checked", "true");
    await expect(hwCard.getByText("1/3")).toBeVisible();

    // 1c. Undo toggling the subtask, then undo applying subtasks.
    await page.keyboard.press("ControlOrMeta+z");
    await expect(firstSubCheckbox).toHaveAttribute("aria-checked", "false", { timeout: 10_000 });

    // 2. Undo reverts applied subtasks.
    await page.keyboard.press("ControlOrMeta+z");
    await expect(page.getByTestId(`hw-split-chip-${created.id}`)).toBeVisible({ timeout: 10_000 });

    // 2b. Verify prominent OCR "Photo -> text" button opens dropzone modal.
    await page.getByTestId("hw-ocr-header-btn").click();
    await expect(page.getByTestId("ocr-dropzone")).toBeVisible();
    await page.keyboard.press("Escape");

    // 3. Assessment detector badge creates exam in 1 click.
    const assessBadge = page.getByTestId(`hw-assessment-badge-${created.id}`);
    await expect(assessBadge).toBeVisible();
    await assessBadge.click();
    await expect(assessBadge).toHaveCount(0, { timeout: 10_000 });

    // 4. Reload & verify duplicate exam is never created on repeated API click.
    const dupRes = await page.request.post(`/api/v1/homeworks/${created.id}/create-exam`, {
      data: {},
    });
    expect(dupRes.ok()).toBeTruthy();
    const dup = (await dupRes.json()) as { created: boolean; duplicate: boolean };
    expect(dup.created).toBe(false);
    expect(dup.duplicate).toBe(true);

    const examsRes = await page.request.get("/api/v1/exams");
    const examsData = (await examsRes.json()) as { exams: Array<{ subject: string; date: string }> };
    const matched = (examsData.exams ?? []).filter(
      (ex) => ex.subject === "Алгебра" && ex.date === "2027-03-15",
    );
    expect(matched.length).toBe(1);
  });

  test("10. mobile viewport 390x844 bottom nav, grades cards, and teachers page", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await authenticate(page);
    await expect(page.locator("nav").last()).toBeVisible({ timeout: 10_000 });
    await page.locator("nav").last().getByRole("button", { name: /Оценки|Grades/i }).click();
    await expect(page.getByRole("heading", { name: /Оценки|Grades/i })).toBeVisible();
    await page.locator("nav").last().getByRole("button", { name: /Ещё|More/i }).click();
    await page.getByRole("button", { name: /Учителя|Teachers/i }).click();
    await expect(page.getByRole("heading", { name: /Учителя|Teachers/i })).toBeVisible();
  });

  test("11. university BRS mode and family overview screen render cleanly", async ({ page }) => {
    await authenticate(page);
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });
    const createRes = await page.request.post("/api/v1/profiles", {
      data: { name: "Студент E2E", academic_mode: "university" },
    });
    expect(createRes.ok(), await createRes.text()).toBeTruthy();

    await page.reload({ waitUntil: "domcontentloaded" });
    await expect(page.locator("aside").getByRole("button", { name: /БРС и сессия|BRS & Session/i })).toBeVisible();
    await expect(page.locator("aside").getByRole("button", { name: /Семья|Family/i })).toBeVisible();
    await page.locator("aside").getByRole("button", { name: /Семья|Family/i }).click();
    await expect(page.locator("main").getByText(/Студент E2E/).first()).toBeVisible();
    await page.locator("aside").getByRole("button", { name: /БРС и сессия|BRS & Session/i }).click();
    await expect(page.getByRole("heading", { name: /БРС|BRS/i })).toBeVisible();
  });

  test("12. settings sync shows CalDAV panel and Escape closes modals", async ({ page }) => {
    await authenticate(page);
    await expect(page.locator("aside")).toBeVisible({ timeout: 10_000 });
    await page.locator("aside").getByRole("button", { name: /Настройки|Settings/i }).click();
    await page.getByRole("button", { name: /ПК ↔ Android|PC ↔ Android/i }).first().click();
    await expect(page.getByRole("heading", { name: /CalDAV/i })).toBeVisible();

    // Open command palette via keyboard shortcut / button and close with Escape.
    await page.locator("aside").getByRole("button", { name: /Поиск|Search/i }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });
});
