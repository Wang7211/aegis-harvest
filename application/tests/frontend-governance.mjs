import fs from "node:fs";
import crypto from "node:crypto";
import {
  checks,
  check,
  call,
  view,
  login,
  administrator,
} from "./acceptance-lib.mjs";
import {
  frontend,
  errors,
  launch,
  loginUI,
  go,
  refresh,
  field,
  select,
  prompt,
  poll,
  ready,
} from "./frontend-lib.mjs";
const browser = await launch(),
  admin = await administrator(),
  stamp = Date.now(),
  output = "tmp/implementation/frontend-governance-result.json",
  result = { frontend, checks, errors };
async function register(suffix) {
  const user = {
      username: "ui_" + stamp + "_" + suffix,
      password: crypto.randomBytes(18).toString("base64url"),
    },
    page = await browser.newPage();
  await page.goto(frontend + "/#/register");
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
  await page.waitForURL(/#\/login/);
  check(
    "registration explains enterprise onboarding without privilege selection",
    (await page.getByPlaceholder("请选择用户类型").count()) === 0,
  );
  await page.close();
  await login(user);
  user.id = (await view(user)).me.id;
  return user;
}
async function confirm(page) {
  const box = page.locator(".el-message-box");
  await box.getByRole("button", { name: /^(确定|确认|OK)$/ }).click();
  await box.waitFor({ state: "hidden" });
}
try {
  const adminPage = await loginUI(browser, admin),
    owner = await register("manager"),
    ownerPage = await loginUI(browser, owner),
    employee = await register("member"),
    employeePage = await loginUI(browser, employee);
  await go(adminPage, "enterprises");
  await go(ownerPage, "enterprises");
  let companyName = "前端入驻联调 " + stamp;
  async function apply(name) {
    await ownerPage
      .getByRole("button", { name: "申请企业入驻", exact: true })
      .click();
    const d = ownerPage.getByRole("dialog", {
      name: "申请企业入驻",
      exact: true,
    });
    await field(d, "企业名称").locator("input").fill(name);
    await field(d, "资质编号")
      .locator("input")
      .fill("SYNTHETIC-UI-" + stamp);
    await d.getByRole("button", { name: "提交审核", exact: true }).click();
    await d.waitFor({ state: "hidden", timeout: 90000 });
    await refresh(adminPage);
    await adminPage.getByPlaceholder("搜索企业名称或资质编号").fill(name);
  }
  await apply(companyName);
  let row = adminPage
    .locator(".organization-panel .el-table__row:visible")
    .filter({ hasText: companyName });
  await row.getByRole("button", { name: "审核退回", exact: true }).click();
  await prompt(adminPage, "补充入驻资质后重新提交");
  await row.getByText("已退回", { exact: true }).waitFor();
  await refresh(ownerPage);
  check(
    "rejected onboarding restores the application entry",
    (await ownerPage
      .getByRole("button", { name: "申请企业入驻", exact: true })
      .isVisible()) && !(await view(owner)).eligible,
  );
  companyName += " 补充资料";
  await apply(companyName);
  row = adminPage
    .locator(".organization-panel .el-table__row:visible")
    .filter({ hasText: companyName });
  await row.getByRole("button", { name: "审核通过", exact: true }).click();
  await row.getByText("已审核", { exact: true }).waitFor();
  await refresh(ownerPage);
  await go(ownerPage, "supply");
  check(
    "reviewed enterprise activates its manager and raw-supply actions",
    (await view(owner)).eligible &&
      (await ownerPage
        .getByRole("button", { name: "登记原料批次", exact: true })
        .isEnabled()),
  );
  result.orgId = (await view(owner)).me.org;
  await go(ownerPage, "enterprises");
  await go(employeePage, "enterprises");
  await refresh(employeePage);
  await employeePage
    .getByRole("button", { name: "加入已有企业", exact: true })
    .click();
  let dialog = employeePage.getByRole("dialog", {
    name: "申请加入企业",
    exact: true,
  });
  await select(employeePage, dialog.locator(".el-select"), companyName);
  await dialog
    .getByRole("button", { name: "提交加入申请", exact: true })
    .click();
  await dialog.waitFor({ state: "hidden" });
  await refresh(ownerPage);
  await ownerPage.getByPlaceholder("搜索成员账号").fill(employee.username);
  let memberRow = ownerPage
    .locator(".organization-panel .el-table__row:visible")
    .filter({ hasText: employee.username });
  await memberRow
    .getByRole("button", { name: "批准加入", exact: true })
    .click();
  await memberRow.getByText("已启用", { exact: true }).waitFor();
  await refresh(employeePage);
  await go(employeePage, "supply");
  check(
    "manager approval grants the ordinary member its enterprise role",
    (await view(employee)).eligible &&
      (await employeePage
        .getByRole("button", { name: "登记原料批次", exact: true })
        .isEnabled()),
  );
  await memberRow
    .getByRole("button", { name: "停用成员", exact: true })
    .click();
  await confirm(ownerPage);
  await memberRow.getByText("已停用", { exact: true }).waitFor();
  await refresh(employeePage);
  check(
    "disabled member loses business actions",
    (await view(employee)).me.status === "disabled" &&
      (await employeePage
        .getByRole("button", { name: "登记原料批次", exact: true })
        .count()) === 0,
  );
  await memberRow
    .getByRole("button", { name: "恢复成员", exact: true })
    .click();
  await memberRow.getByText("已启用", { exact: true }).waitFor();
  await refresh(employeePage);
  check(
    "member restore returns business eligibility",
    (await view(employee)).eligible,
  );
  // A real browser generates, encrypts, installs and restores a replacement key.
  await go(employeePage, "identity");
  const old = (await view(employee)).me.publicKey;
  await employeePage
    .getByRole("button", { name: "更换签名密钥", exact: true })
    .click();
  await prompt(employeePage, employee.password);
  await employeePage
    .getByText("签名密钥已更换", { exact: true })
    .waitFor({ timeout: 90000 });
  await poll(async () => (await view(employee)).me.publicKey !== old);
  const rotated = (await view(employee)).me.publicKey;
  check("browser rotation changes the enrolled signing key", rotated !== old);
  await employeePage.reload();
  await employeePage
    .getByRole("heading", { name: "签名身份", exact: true })
    .waitFor();
  await ready(employeePage);
  check(
    "IndexedDB retains only nonextractable private signing keys",
    await employeePage.evaluate(
      () =>
        new Promise((resolve) => {
          const r = indexedDB.open("fabric-trace-client-identity", 1);
          r.onsuccess = () => {
            const q = r.result.transaction("keys").objectStore("keys").getAll();
            q.onsuccess = () => {
              const values = q.result;
              r.result.close();
              resolve(
                values.length > 0 &&
                  values.every((k) => !k.privateKey.extractable),
              );
            };
          };
        }),
    ),
  );
  await employeePage
    .getByRole("button", { name: "遗失密钥，申请恢复", exact: true })
    .click();
  await prompt(employeePage, employee.password);
  await prompt(employeePage, "联调模拟设备密钥遗失");
  await employeePage
    .getByText("已锁定原身份，等待两方审批", { exact: true })
    .waitFor({ timeout: 90000 });
  await refresh(employeePage);
  check(
    "recovery locks old identity immediately",
    !(await view(employee)).eligible && !!(await view(employee)).me.recoveryId,
  );
  await go(ownerPage, "identity");
  await refresh(ownerPage);
  let recoveryRow = ownerPage
    .locator(".identity-page .el-table__row:visible")
    .filter({ hasText: employee.username });
  await recoveryRow
    .getByRole("button", { name: "签名批准", exact: true })
    .click();
  await confirm(ownerPage);
  check(
    "one approval cannot unlock the recovered member",
    (await poll(async () =>
      (await view(owner)).recoveries.some(
        (r) => r.user === employee.id && r.managerApproved,
      ),
    )) && !(await view(employee)).eligible,
  );
  await go(adminPage, "identity");
  await refresh(adminPage);
  recoveryRow = adminPage
    .locator(".identity-page .el-table__row:visible")
    .filter({ hasText: employee.username });
  await recoveryRow
    .getByRole("button", { name: "签名批准", exact: true })
    .click();
  await confirm(adminPage);
  check(
    "two independent approvals activate the replacement backup",
    await poll(
      async () =>
        (await view(employee)).eligible &&
        (await view(employee)).me.publicKey !== rotated,
    ),
  );
  await refresh(employeePage);
  await employeePage
    .getByRole("button", { name: "解锁当前身份", exact: true })
    .click();
  await prompt(employeePage, employee.password);
  await employeePage.getByText("身份已解锁", { exact: true }).waitFor();
  await go(employeePage, "supply");
  check(
    "recovered member explicitly unlocks before signing business",
    await employeePage
      .getByRole("button", { name: "登记原料批次", exact: true })
      .isEnabled(),
  );
  await go(adminPage, "enterprises");
  await adminPage.getByPlaceholder("搜索企业名称或资质编号").fill(companyName);
  row = adminPage
    .locator(".organization-panel .el-table__row:visible")
    .filter({ hasText: companyName });
  await row.getByRole("button", { name: "暂停企业", exact: true }).click();
  await prompt(adminPage, "联调检查企业暂停与恢复");
  await row.getByText("已暂停", { exact: true }).waitFor();
  await refresh(ownerPage);
  check(
    "enterprise suspension removes business eligibility",
    (await view(owner)).eligible === false,
  );
  await row.getByRole("button", { name: "恢复企业", exact: true }).click();
  await prompt(adminPage, "资质复核完成，恢复业务");
  await row.getByText("已审核", { exact: true }).waitFor();
  check(
    "enterprise resume restores reviewed business qualification",
    await poll(async () => (await view(owner)).eligible),
  );
  await go(ownerPage, "enterprises");
  await refresh(ownerPage);
  await ownerPage.getByPlaceholder("搜索成员账号").fill(employee.username);
  memberRow = ownerPage
    .locator(".organization-panel .el-table__row:visible")
    .filter({ hasText: employee.username });
  await memberRow
    .getByRole("button", { name: "转交负责人", exact: true })
    .click();
  await prompt(ownerPage, "前端联调负责人岗位交接");
  check(
    "manager transfer changes actual governance ownership",
    await poll(
      async () =>
        (await view(employee)).me.role === "manager" &&
        (await view(owner)).me.role !== "manager",
    ),
  );
  await adminPage.screenshot({
    path: "tmp/implementation/frontend-enterprises.png",
    fullPage: true,
    animations: "disabled",
  });
  await go(employeePage, "identity");
  await employeePage.screenshot({
    path: "tmp/implementation/frontend-identity.png",
    fullPage: true,
    animations: "disabled",
  });
  check(
    "governance and identity pages have no runtime exceptions",
    errors.length === 0,
  );
  result.passed = checks.length;
  result.finished = new Date().toISOString();
  console.log(JSON.stringify({ passed: checks.length, output }));
} catch (e) {
  result.failure = e.message;
  for (const [i, p] of browser
    .contexts()
    .flatMap((c) => c.pages())
    .entries()) {
    try {
      await p.screenshot({
        path: "tmp/implementation/governance-failure-" + i + ".png",
        fullPage: true,
        animations: "disabled",
      });
    } catch {}
  }
  throw e;
} finally {
  fs.writeFileSync(output, JSON.stringify(result, null, 2));
  await browser.close();
}
