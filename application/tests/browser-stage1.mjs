import fs from "node:fs";
import { createRequire } from "node:module";
const require = createRequire(new URL("../web/package.json", import.meta.url));
const { chromium } = require("playwright");
const fixture = JSON.parse(
  fs.readFileSync(
    process.argv[2] || "tmp/implementation/stage1-result.json",
    "utf8",
  ),
);
const bootstrap = JSON.parse(
  fs.readFileSync(
    new URL("../.runtime/bootstrap.json", import.meta.url),
    "utf8",
  ),
);
let ready = false;
for (let i = 0; i < 90; i++) {
  try {
    const r = await fetch(fixture.baseUrl + "/ping", {
      signal: AbortSignal.timeout(2000),
    });
    if (r.ok) {
      ready = true;
      break;
    }
  } catch {
    /* app initialization may still be committing */
  }
  await new Promise((r) => setTimeout(r, 1000));
}
if (!ready)
  throw new Error("Application did not become ready within 90 seconds");
const browser = await chromium.launch({
  headless: true,
  executablePath:
    process.env.CHROME_PATH ||
    (process.platform === "win32"
      ? "C:/Program Files/Google/Chrome/Application/chrome.exe"
      : undefined),
});
const errors = [],
  failures = [],
  checks = [];
function check(name, value) {
  if (!value) throw new Error("FAIL " + name);
  checks.push(name);
  console.log("PASS " + name);
}
async function context(viewport = { width: 1440, height: 1000 }) {
  const ctx = await browser.newContext({
    viewport,
    timezoneId: "Asia/Shanghai",
  });
  ctx.on("page", (page) => {
    page.on("pageerror", (e) => errors.push(e.message));
    page.on("requestfailed", (r) => {
      if (!r.failure()?.errorText?.includes("ERR_ABORTED"))
        failures.push(r.url());
    });
  });
  return ctx;
}
async function login(ctx, user) {
  const page = await ctx.newPage();
  await page.goto(fixture.baseUrl + "/#/login");
  await page
    .getByPlaceholder("请输入用户名", { exact: true })
    .fill(user.username);
  await page
    .getByPlaceholder("请输入密码", { exact: true })
    .fill(user.password);
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await page.getByRole("heading", { name: "供应链协作工作台" }).waitFor();
  await page
    .locator(".workspace > .el-loading-mask")
    .waitFor({ state: "hidden", timeout: 90000 });
  check(
    user.username + ": signing identity unlocked",
    (await page.locator(".workspace .el-alert--error").count()) === 0,
  );
  return page;
}
try {
  const adminContext = await context();
  const adminPage = await login(adminContext, bootstrap);
  check(
    "administrator enterprise review page visible",
    await adminPage.getByRole("heading", { name: "企业目录" }).isVisible(),
  );
  await adminPage.screenshot({
    path: "tmp/implementation/stage1-admin.png",
    fullPage: true,
  });
  const applicantContext = await context();
  const registrationPage = await applicantContext.newPage();
  const applicant = { username: 'browser_' + Date.now(), password: fixture.users.farmer.password };
  await registrationPage.goto(fixture.baseUrl + '/#/register');
  await registrationPage.getByPlaceholder('请输入用户名', {exact:true}).fill(applicant.username);
  await registrationPage.getByPlaceholder('请输入密码', {exact:true}).fill(applicant.password);
  await registrationPage.getByPlaceholder('请再次输入密码', {exact:true}).fill(applicant.password);
  await registrationPage.getByRole('button',{name:'注册',exact:true}).click();
  await registrationPage.waitForURL(/#\/login/,{timeout:90000});
  await registrationPage.close();
  const applicantPage = await login(applicantContext, applicant);
  let companyName = '浏览器入驻核验_' + Date.now();
  async function applyEnterprise(name) {
    await applicantPage.getByRole('button',{name:'申请企业入驻',exact:true}).click();
    const form=applicantPage.getByRole('dialog',{name:'申请企业入驻',exact:true});
    await form.getByLabel('企业名称',{exact:true}).fill(name);
    await form.getByLabel('资质编号',{exact:true}).fill('UI-CREDENTIAL-' + Date.now());
    await form.getByRole('button',{name:'提交审核',exact:true}).click();
    await form.waitFor({state:'hidden',timeout:60000});
    await adminPage.getByRole('button',{name:'刷新工作台',exact:true}).click();
  }
  await applyEnterprise(companyName);
  let enterpriseRow=adminPage.getByRole('row').filter({hasText:companyName});
  await enterpriseRow.getByRole('button',{name:'审核退回',exact:true}).click();
  const review=adminPage.getByRole('dialog',{name:'退回企业申请',exact:true});
  await review.locator('input').fill('请补充资质核验资料');
  await review.getByRole('button',{name:/^(OK|确认|确定)$/}).click();
  await enterpriseRow.getByText('已退回',{exact:true}).waitFor();
  check('enterprise rejection completed through real UI',true);
  await applicantPage.getByRole('button',{name:'刷新工作台',exact:true}).click();
  await applicantPage.getByRole('button',{name:'申请企业入驻',exact:true}).waitFor();
  companyName += '_复审';
  await applyEnterprise(companyName);
  enterpriseRow=adminPage.getByRole('row').filter({hasText:companyName});
  await enterpriseRow.getByRole('button',{name:'审核通过',exact:true}).click();
  await enterpriseRow.getByText('已审核',{exact:true}).waitFor({timeout:90000});
  await applicantPage.getByRole('button',{name:'刷新工作台',exact:true}).click();
  await applicantPage.getByRole('tab',{name:'批次与任务',exact:true}).click();
  await applicantPage.getByRole('button',{name:'创建协作批次',exact:true}).waitFor();
  check('approved applicant receives producer task actions',true);
  check('credential expiry is visible',await adminPage.getByText('资质有效期',{exact:true}).isVisible());
  const farmerContext = await context();
  const farmer = await login(farmerContext, fixture.users.farmer);
  check(
    "approved producer has batch creation action",
    await farmer
      .getByRole("button", { name: "创建协作批次", exact: true })
      .isVisible(),
  );
  await farmer.reload();
  await farmer.getByRole("heading", { name: "供应链协作工作台" }).waitFor();
  await farmer
    .locator(".workspace > .el-loading-mask")
    .waitFor({ state: "hidden", timeout: 60000 });
  check(
    "reload restores nonextractable browser signing key",
    (await farmer.getByRole("dialog", { name: "解锁业务身份" }).count()) === 0,
  );
  const response = await fetch(fixture.baseUrl + "/api/workspace", {
    headers: { Authorization: fixture.users.farmer.token },
  });
  const data = (await response.json()).data;
  const names = Object.fromEntries(
    Object.entries(fixture.organizations).map(([role, id]) => [
      role,
      data.organizations.find((o) => o.id === id).name,
    ]),
  );
  await farmer
    .getByRole("button", { name: "创建协作批次", exact: true })
    .click();
  const dialog = farmer.getByRole("dialog", {
    name: "创建协作批次",
    exact: true,
  });
  const title = "界面验收苹果_" + Date.now();
  await dialog.getByLabel("批次名称", { exact: true }).fill(title);
  await dialog.getByLabel("产地", { exact: true }).fill("陕西西安");
  for (const [role, label] of Object.entries({
    quality: "质检机构",
    factory: "加工企业",
    logistics: "物流企业",
    shop: "销售企业",
  })) {
    await dialog.getByLabel(label, { exact: true }).press("ArrowDown");
    await farmer
      .getByRole("option", { name: names[role], exact: true })
      .click();
  }
  await dialog.getByRole("button", { name: "签名并创建", exact: true }).click();
  await dialog.waitFor({ state: "hidden", timeout: 90000 });
  const row = farmer.getByRole("row").filter({ hasText: title });
  await row.waitFor();
  check(
    "real UI batch creation confirmed",
    await row.getByText("待质检", { exact: true }).isVisible(),
  );
  await row.getByRole("button", { name: "溯源与二维码" }).click();
  const trace = farmer.getByRole("dialog", { name: "公开溯源" });
  await trace.waitFor();
  check(
    "QR code generated",
    (await trace.locator("img").getAttribute("src")).startsWith(
      "data:image/png;base64,",
    ),
  );
  const url = await trace
    .getByRole("link", { name: "打开消费者溯源页" })
    .getAttribute("href");
  await trace.locator('.el-dialog__headerbtn').click();
  await farmer.screenshot({
    path: "tmp/implementation/stage1-farmer.png",
    fullPage: true,
  });
  const secondBrowserContext = await context();
  const recovered = await login(secondBrowserContext, fixture.users.farmer);
  check(
    "fresh browser recovers encrypted identity backup",
    await recovered
      .getByRole("button", { name: "创建协作批次", exact: true })
      .isVisible(),
  );
  const outsiderContext = await context();
  const outsider = await login(outsiderContext, fixture.outsider);
  check(
    "same-role outsider has no unrelated batch in UI",
    (await outsider.getByText(title, { exact: true }).count()) === 0,
  );
  const mobileContext = await context({ width: 390, height: 844 });
  const mobile = await mobileContext.newPage();
  await mobile.goto(url);
  await mobile.getByRole("heading", { name: title, exact: true }).waitFor();
  await mobile
    .getByText("待质检", { exact: true })
    .waitFor({ state: "visible" });
  check(
    "anonymous mobile trace displays ledger batch",
    await mobile.getByText("待质检", { exact: true }).isVisible(),
  );
  await mobile.locator('#nprogress').waitFor({state:'detached'});
  const statusBox=await mobile.getByText('待质检',{exact:true}).boundingBox();
  check('long mobile title keeps the status within the viewport',statusBox.x>=0&&statusBox.x+statusBox.width<=390);
  check('mobile trace has no horizontal page overflow',await mobile.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth));
  await mobile.screenshot({
    path: "tmp/implementation/stage1-mobile.png",
    fullPage: true,
  });
  const registration = await mobileContext.newPage();
  await registration.goto(fixture.baseUrl + "/#/register");
  await registration.getByRole("heading", { name: "创建账号" }).waitFor();
  check(
    "registration explains enterprise onboarding",
    await registration
      .getByText("创建个人账号后，可申请企业入驻或加入已有企业。")
      .isVisible(),
  );
  check(
    "registration cannot select business privileges",
    (await registration.getByPlaceholder("请选择用户类型").count()) === 0,
  );
  check("no uncaught page errors", errors.length === 0);
  check("no failed network requests", failures.length === 0);
  const result = {
    passed: checks.length,
    checks,
    errors,
    failures,
    traceURL: url,
  };
  fs.writeFileSync(
    "tmp/implementation/browser-stage1-result.json",
    JSON.stringify(result, null, 2),
  );
  console.log(JSON.stringify({ passed: checks.length, errors, failures }));
} finally {
  await browser.close();
}
