import fs from "node:fs";
import crypto from "node:crypto";
import { checks, check, login, view } from "./acceptance-lib.mjs";
import { frontend, errors, launch, field, go } from "./frontend-lib.mjs";
const browser = await launch(),
  flow = JSON.parse(
    fs.readFileSync("tmp/implementation/frontend-flow-result.json", "utf8"),
  ),
  result = { frontend, checks, errors },
  output = "tmp/implementation/frontend-feedback-result.json";
const user = {
  username: "ui_feedback_" + Date.now(),
  password: crypto.randomBytes(18).toString("base64url"),
};
try {
  const page = await browser.newPage({
    viewport: { width: 390, height: 844 },
    isMobile: true,
  });
  page.setDefaultTimeout(30000);
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(frontend + "/#/batch/" + flow.batchId);
  await page.getByRole("button", { name: "反馈质量问题", exact: true }).click();
  await page
    .getByRole("heading", { name: "登录协作空间", exact: true })
    .waitFor();
  const favicon = await page.locator("link[rel=icon]").getAttribute("href");
  check(
    "deployed brand icon is served as a real SVG asset",
    (await page.request.get(new URL(favicon, frontend).href)).ok(),
  );
  let url = new URL(page.url().split("#")[1], frontend);
  check(
    "anonymous feedback preserves batch through login redirect",
    url.searchParams.get("redirect")?.includes("batch=" + flow.batchId) &&
      url.searchParams.get("redirect")?.includes("feedback=1"),
  );
  await page.getByRole("link", { name: "立即注册", exact: true }).click();
  await page
    .getByRole("heading", { name: "创建协作账号", exact: true })
    .waitFor();
  url = new URL(page.url().split("#")[1], frontend);
  check(
    "registration retains the originating feedback task",
    url.searchParams.get("redirect")?.includes(flow.batchId),
  );
  await page
    .getByPlaceholder("请输入用户名", { exact: true })
    .fill(user.username);
  await page
    .getByPlaceholder("请输入密码", { exact: true })
    .fill(user.password);
  await page
    .getByPlaceholder("请再次输入密码", { exact: true })
    .fill(user.password);
  await page.getByRole("button", { name: "注册", exact: true }).click();
  await page
    .getByRole("heading", { name: "登录协作空间", exact: true })
    .waitFor();
  url = new URL(page.url().split("#")[1], frontend);
  check(
    "registration success returns to login with batch context",
    url.searchParams.get("redirect")?.includes(flow.batchId),
  );
  await page
    .getByPlaceholder("请输入用户名", { exact: true })
    .fill(user.username);
  await page
    .getByPlaceholder("请输入密码", { exact: true })
    .fill(user.password);
  await page.getByRole("button", { name: "登录", exact: true }).click();
  const dialog = page.getByRole("dialog", {
    name: "反馈质量问题",
    exact: true,
  });
  await dialog.waitFor({ timeout: 90000 });
  check(
    "new consumer is returned directly to the prefilled feedback form",
    (await field(dialog, "批次溯源码").locator("input").inputValue()) ===
      flow.batchId,
  );
  await dialog
    .locator("textarea")
    .fill("消费者扫码反馈联调：包装破损，请核查处理");
  await dialog.getByRole("button", { name: "提交反馈", exact: true }).click();
  await dialog.waitFor({ state: "hidden", timeout: 90000 });
  await login(user);
  const profile = await view(user);
  check(
    "unaffiliated consumer can submit feedback without business privileges",
    !profile.eligible &&
      profile.cases.some((c) => c.batchId === flow.batchId) &&
      profile.batches.length === 0,
  );
  await go(page, "identity");
  check(
    "mobile personal identity wraps a long account name",
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await page.screenshot({
    path: "tmp/implementation/frontend-consumer-identity.png",
    fullPage: true,
    animations: "disabled",
  });
  check(
    "consumer feedback works without browser runtime exceptions",
    errors.length === 0,
  );
  await page.screenshot({
    path: "tmp/implementation/frontend-consumer-feedback.png",
    fullPage: true,
    animations: "disabled",
  });
  result.passed = checks.length;
  result.finished = new Date().toISOString();
  console.log(JSON.stringify({ passed: checks.length, output }));
} catch (e) {
  result.failure = e.message;
  throw e;
} finally {
  fs.writeFileSync(output, JSON.stringify(result, null, 2));
  await browser.close();
}
