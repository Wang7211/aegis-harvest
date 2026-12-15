// Browser actions against the real deployed app. No route interception or synthetic responses.
import { chromium, view, check } from "./acceptance-lib.mjs";
export const frontend =
  process.env.FRONTEND_URL || process.env.TEST_URL || "http://localhost:19090";
export const errors = [];
export const launch = () =>
  chromium.launch({
    headless: true,
    executablePath:
      process.env.CHROME_PATH ||
      "C:/Program Files/Google/Chrome/Application/chrome.exe",
  });
export const ready = (page) =>
  page
    .locator(".workspace > .el-loading-mask")
    .waitFor({ state: "hidden", timeout: 90000 });
export async function loginUI(browser, user, options = {}) {
  const context = await browser.newContext({
      viewport: { width: 1500, height: 1000 },
      timezoneId: "Asia/Shanghai",
      ...options,
    }),
    page = await context.newPage();
  page.setDefaultTimeout(30000);
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(frontend + "/#/login");
  await page
    .getByPlaceholder("请输入用户名", { exact: true })
    .fill(user.username);
  await page
    .getByPlaceholder("请输入密码", { exact: true })
    .fill(user.password);
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await page
    .getByRole("heading", { name: "业务总览", exact: true })
    .waitFor({ timeout: 90000 });
  await ready(page);
  check(
    "actual login restores signing identity",
    (await page.locator(".workspace>.el-alert--error").count()) === 0,
  );
  return page;
}
const names = {
  overview: "业务总览",
  supply: "原料供应",
  quality: "质量检验",
  processing: "生产加工",
  logistics: "物流运输",
  sales: "销售接收",
  documents: "资料与共享",
  cases: "异常与复核",
  enterprises: "企业与成员",
  identity: "签名身份",
  operations: "运行与审计",
  records: "记录检索",
};
export async function go(page, section) {
  const sidebar = page.locator(".flow-sidebar");
  if (
    !(await sidebar.isVisible()) ||
    (await page
      .getByRole("button", { name: "展开导航", exact: true })
      .isVisible())
  ) {
    if (
      !(await sidebar.evaluate((e) => e.classList.contains("opened"))) &&
      (await page
        .getByRole("button", { name: "展开导航", exact: true })
        .isVisible())
    )
      await page.getByRole("button", { name: "展开导航", exact: true }).click();
  }
  await sidebar
    .getByRole("link", { name: names[section], exact: true })
    .click();
  await page
    .getByRole("heading", { name: names[section], exact: true })
    .waitFor();
  await ready(page);
  if (page.viewportSize().width <= 760)
    await page.waitForFunction(
      () =>
        document.querySelector(".flow-sidebar").getBoundingClientRect().right <=
        0.5,
    );
}
export async function refresh(page) {
  const response = page.waitForResponse(
    (r) => r.url().endsWith("/api/workspace") && r.request().method() === "GET",
  );
  await page
    .locator(".page-heading")
    .getByRole("button", { name: "刷新", exact: true })
    .click();
  await response;
  await page
    .locator(".page-heading button.is-loading")
    .waitFor({ state: "hidden" });
  await ready(page);
}
export const field = (dialog, label) =>
  dialog.locator(".el-form-item").filter({ hasText: label });
export async function select(page, locator, label) {
  await locator.click();
  await page.getByRole("option").filter({ hasText: label }).last().click();
}
export async function poll(fn) {
  for (let i = 0; i < 80; i++) {
    if (await fn()) return true;
    await new Promise((r) => setTimeout(r, 500));
  }
  return false;
}
export const stateBatch = async (user, id) =>
  (await view(user)).batches.find((b) => b.id === id);
export async function boardRow(page, id) {
  await page.getByPlaceholder("搜索产品名称、产地或批次号").fill(id);
  const row = page
    .locator(".el-table__body .el-table__row:visible")
    .filter({ hasText: id });
  await row.waitFor();
  return row;
}
export async function prompt(page, text) {
  const box = page.locator(".el-message-box:visible").last();
  await box.locator("input").fill(text);
  const title = await box.locator(".el-message-box__title").textContent();
  await box.getByRole("button", { name: /^(OK|确定|确认)$/ }).click();
  await page
    .getByRole("dialog", { name: title.trim(), exact: true })
    .waitFor({ state: "hidden" });
}
export async function uploadFile(page, { name, bytes }) {
  const dialog = page.getByRole("dialog", {
    name: /^上传业务资料$|^上传资料新版本$/,
  });
  await dialog
    .locator("input[type=file]")
    .setInputFiles({
      name,
      mimeType: name.endsWith(".csv")
        ? "text/csv"
        : name.endsWith(".pdf")
          ? "application/pdf"
          : "text/plain",
      buffer: bytes,
    });
  await dialog
    .getByRole("button", { name: "加密上传并存证", exact: true })
    .click();
  await dialog.waitFor({ state: "hidden", timeout: 180000 });
}
export async function confirmStage(page, id, label, file) {
  const row = await boardRow(page, id);
  await row.getByRole("button", { name: label, exact: true }).click();
  const dialog = page.getByRole("dialog", {
    name: /^确认质检结论$|^确认环节凭证$/,
  });
  check(
    label + " requires anchored evidence",
    await dialog
      .getByRole("button", { name: "签名并提交结论", exact: true })
      .isDisabled(),
  );
  await dialog
    .getByRole("button", { name: "上传并存证新凭证", exact: true })
    .click();
  await uploadFile(page, file);
  await dialog
    .getByRole("button", { name: "签名并提交结论", exact: true })
    .waitFor();
  await page.waitForFunction(() => {
    const d = [...document.querySelectorAll(".el-dialog")].find(
      (d) =>
        /确认质检结论|确认环节凭证/.test(d.textContent) && d.checkVisibility(),
    );
    return (
      d &&
      [...d.querySelectorAll("button")].some(
        (b) => b.textContent.includes("签名并提交结论") && !b.disabled,
      )
    );
  });
  await dialog
    .getByRole("button", { name: "签名并提交结论", exact: true })
    .click();
  await dialog.waitFor({ state: "hidden", timeout: 120000 });
  await ready(page);
}
export async function documentRow(page, name) {
  await page.getByRole("tab", { name: "业务资料", exact: true }).click();
  await page.getByPlaceholder("搜索资料名称或批次号").fill(name);
  const row = page
    .locator(".document-center .el-table__row:visible")
    .filter({ hasText: name });
  await row.waitFor();
  return row;
}
export async function requestAccess(page, name, reason, scope = "read") {
  const row = await documentRow(page, name);
  await row.getByRole("button", { name: "申请访问", exact: true }).click();
  const dialog = page.getByRole("dialog", {
    name: "申请资料访问",
    exact: true,
  });
  await dialog.locator("textarea").fill(reason);
  await dialog
    .locator("label.el-radio")
    .filter({ hasText: scope === "read" ? "阅读与下载" : "仅核验存证" })
    .click();
  await dialog
    .getByRole("button", { name: "提交访问申请", exact: true })
    .click();
  await dialog.waitFor({ state: "hidden", timeout: 90000 });
}
export async function shareRow(page, reason) {
  await page.getByRole("tab", { name: /^访问申请/ }).click();
  await page.getByPlaceholder("搜索访问申请用途或资料名称").fill(reason);
  const row = page
    .locator(".document-center .el-table__row:visible")
    .filter({ hasText: reason });
  await row.waitFor();
  return row;
}
