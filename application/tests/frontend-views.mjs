import fs from "node:fs";
import { checks, check, administrator } from "./acceptance-lib.mjs";
import { frontend, errors, launch, loginUI, go } from "./frontend-lib.mjs";
const browser = await launch(),
  admin = await administrator(),
  result = { frontend, checks, errors },
  output = "tmp/implementation/frontend-views-result.json";
const sections = [
  "overview",
  "supply",
  "quality",
  "processing",
  "logistics",
  "sales",
  "documents",
  "cases",
  "enterprises",
  "identity",
  "operations",
  "records",
];
const screenshot = (page, name) =>
  page.screenshot({
    path: "tmp/implementation/frontend-" + name + ".png",
    fullPage: true,
    animations: "disabled",
  });
async function settled(page) {
  await page.locator("#nprogress").waitFor({ state: "detached" });
  await page
    .locator(".workspace > section:visible > .el-loading-mask")
    .waitFor({ state: "hidden" });
}
try {
  const page = await loginUI(browser, admin);
  for (const section of sections) {
    await go(page, section);
    await settled(page);
    check(
      "desktop " + section + " fits viewport",
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    await screenshot(page, section + "-desktop");
  }
  // Record paging and filtering must change the actual page, not only its pager.
  let rows = page.locator(".workspace > section.panel:visible .el-table__row"),
    first = await rows.first().textContent();
  check("records are bounded to twenty per page", (await rows.count()) <= 20);
  const panel = page.locator(".workspace > section.panel:visible");
  await panel.locator(".btn-next").click();
  await page.waitForFunction(
    (first) =>
      [...document.querySelectorAll(".workspace>section.panel")]
        .filter((e) => e.checkVisibility())
        .at(-1)
        ?.querySelector(".el-table__row")?.textContent !== first,
    first,
  );
  check(
    "record pagination reads a different page",
    (await rows.first().textContent()) !== first,
  );
  await rows
    .first()
    .getByRole("button", { name: "查看档案", exact: true })
    .click();
  const dialog = page.getByRole("dialog", {
    name: "业务资料档案",
    exact: true,
  });
  await dialog.waitFor();
  check(
    "record detail presents named business fields",
    (await dialog.getByText("记录编号", { exact: true }).count()) === 1,
  );
  await dialog.getByRole("button", { name: "关闭", exact: true }).click();
  await panel.locator(".filter-bar .el-select").nth(1).click();
  await Promise.all([
    page.waitForResponse(
      (r) =>
        r.url().includes("/records/document?") &&
        r.url().includes("status=anchored"),
    ),
    page.getByRole("option", { name: "已存证", exact: true }).click(),
  ]);
  await settled(page);
  check(
    "record status filter selects actual anchored documents",
    (await rows.count()) > 0 &&
      (await rows.allTextContents()).every((t) => t.includes("已存证")),
  );
  await go(page, "operations");
  const anchorRow = page.locator(".anchors-table .el-table__row").first();
  await anchorRow
    .getByRole("button", { name: "查看版本", exact: true })
    .click();
  const anchorDialog = page.getByRole("dialog", {
    name: "核对存证版本",
    exact: true,
  });
  await anchorDialog.getByText("根承诺", { exact: true }).waitFor();
  check(
    "anchor history dialog reads a committed root",
    await anchorDialog.getByText("清单 CID", { exact: true }).isVisible(),
  );
  await anchorDialog.getByRole("button", { name: /关闭/ }).click();
  const mobile = await loginUI(browser, admin, {
    viewport: { width: 390, height: 844 },
    isMobile: true,
  });
  for (const section of sections) {
    await go(mobile, section);
    await settled(mobile);
    check(
      "mobile " + section + " has no horizontal page overflow",
      await mobile.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    if (["overview", "identity", "enterprises", "operations"].includes(section))
      await screenshot(mobile, section + "-mobile");
  }
  const anonymous = await browser.newPage({
    viewport: { width: 390, height: 844 },
  });
  anonymous.on("pageerror", (e) => errors.push(e.message));
  await anonymous.goto(frontend + "/#/batch");
  await anonymous
    .getByRole("heading", { name: "从一个批次号，了解完整来源", exact: true })
    .waitFor();
  check(
    "anonymous public search explains all five business stages",
    (await anonymous.locator(".trace-empty-stages span").count()) === 5,
  );
  await screenshot(anonymous, "public-empty");
  await anonymous
    .getByPlaceholder("请输入批次溯源码", { exact: true })
    .fill("missing-ui-batch");
  await anonymous
    .getByRole("button", { name: "查询溯源", exact: true })
    .click();
  await anonymous
    .getByText("未找到该批次，请核对溯源码。", { exact: true })
    .waitFor();
  check(
    "unknown public code displays a recoverable error",
    await anonymous
      .getByRole("button", { name: "查询溯源", exact: true })
      .isEnabled(),
  );
  await anonymous.goto(frontend + "/#/trace");
  await anonymous
    .getByRole("heading", { name: "历史溯源档案", exact: true })
    .waitFor();
  check(
    "anonymous legacy entry respects authenticated listing",
    await anonymous
      .getByText("可直接输入历史溯源码查询；查看全部档案需要先登录。", {
        exact: true,
      })
      .isVisible(),
  );
  await screenshot(anonymous, "legacy-empty");
  await page.goto(frontend + "/#/trace");
  await page
    .getByRole("heading", { name: "历史溯源档案", exact: true })
    .waitFor();
  await page.locator(".el-loading-mask").waitFor({ state: "hidden" });
  check(
    "authenticated historical archive loads without retired write forms",
    await page
      .getByRole("button", { name: "查询档案", exact: true })
      .isVisible(),
  );
  await page.goto(frontend + "/#/uplink");
  await page.getByRole("heading", { name: "原料供应", exact: true }).waitFor();
  check(
    "retired single-form write route enters the business workspace",
    page.url().endsWith("/workspace/supply"),
  );
  await page.goto(frontend + "/#/not-a-page");
  await page
    .getByRole("heading", { name: "这个页面暂时找不到了", exact: true })
    .waitFor();
  check(
    "missing page offers working navigation",
    (await page
      .getByRole("link", { name: "返回协作空间", exact: true })
      .count()) === 1,
  );
  check(
    "all desktop mobile and public views have no runtime exceptions",
    errors.length === 0,
  );
  result.passed = checks.length;
  result.finished = new Date().toISOString();
  console.log(JSON.stringify({ passed: checks.length, output }));
} catch (e) {
  result.failure = e.message;
  for (const [i, page] of browser
    .contexts()
    .flatMap((c) => c.pages())
    .entries()) {
    try {
      await screenshot(page, "views-failure-" + i);
    } catch {}
  }
  throw e;
} finally {
  fs.writeFileSync(output, JSON.stringify(result, null, 2));
  await browser.close();
}
