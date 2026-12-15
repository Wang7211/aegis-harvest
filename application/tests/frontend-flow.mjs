import fs from "node:fs";
import {
  checks,
  check,
  fixture,
  view,
  call,
  administrator,
} from "./acceptance-lib.mjs";
import {
  frontend,
  errors,
  launch,
  loginUI,
  ready,
  go,
  refresh,
  field,
  select,
  poll,
  boardRow,
  prompt,
  uploadFile,
  confirmStage,
  documentRow,
  requestAccess,
  shareRow,
} from "./frontend-lib.mjs";

const previous =
  process.env.FRONTEND_RESUME === "1"
    ? JSON.parse(
        fs.readFileSync("tmp/implementation/frontend-flow-result.json", "utf8"),
      )
    : null;
const previousBatch = previous
  ? (await call("/api/public/batches/" + previous.batchId)).data
  : null;
const f = await fixture(),
  u = f.users,
  browser = await launch(),
  stamp = previousBatch
    ? Number(previousBatch.title.match(/\d+$/)[0])
    : Date.now(),
  pdf = fs.readFileSync("application/tests/fixtures/inspection.pdf");
const output = "tmp/implementation/frontend-flow-result.json",
  result = { frontend, checks, errors, screenshots: [] },
  pages = {};
const screenshot = async (page, name) => {
  await page.locator("#nprogress").waitFor({ state: "detached" });
  const path = "tmp/implementation/frontend-" + name + ".png";
  await page.screenshot({ path, fullPage: true, animations: "disabled" });
  result.screenshots.push(path);
};
async function createBatch(
  page,
  user,
  { title, parents = [], output = 1000, input = 0, loss = 0 },
) {
  const state = await view(user),
    derived = parents.length > 0;
  await page
    .getByRole("button", {
      name: derived ? "登记加工产品" : "登记原料批次",
      exact: true,
    })
    .click();
  const dialog = page.getByRole("dialog", {
    name: derived ? "登记加工产品批次" : "登记原料批次",
    exact: true,
  });
  await field(dialog, "批次名称").locator("input").fill(title);
  await field(dialog, "产地").locator("input").fill("山东烟台");
  await field(dialog, "数量").locator("input").fill(String(output));
  for (const [kind, label] of [
    ["farmer", "原料供应方"],
    ["quality", "质检机构"],
    ["factory", "加工企业"],
    ["logistics", "物流企业"],
    ["shop", "销售企业"],
  ]) {
    if (kind === (derived ? "factory" : "farmer")) continue;
    await select(
      page,
      field(dialog, label).locator(".el-select"),
      state.organizations.find((o) => o.id === f.organizations[kind]).name,
    );
  }
  if (derived) {
    await select(
      page,
      field(dialog, "关联上游原料或产品批次").locator(".el-select"),
      parents[0],
    );
    await dialog.locator(".el-dialog__header").click();
    await field(dialog, "上游投入：").locator("input").fill(String(input));
    await field(dialog, "加工损耗").locator("input").fill(String(loss));
  }
  await dialog
    .getByRole("button", { name: "确认登记批次", exact: true })
    .click();
  await dialog.waitFor({ state: "hidden", timeout: 90000 });
  return (await view(user)).batches.find((b) => b.title === title);
}
async function reviewCase(page, id) {
  await page.getByPlaceholder("搜索异常或批次号").fill(id);
  const row = page
    .locator(".el-table__row:visible")
    .filter({ hasText: id })
    .first();
  await row.getByRole("button", { name: "登记复核结论", exact: true }).click();
  const dialog = page.getByRole("dialog", {
    name: "登记复核结论",
    exact: true,
  });
  check(
    "review needs a report and a conclusion",
    await dialog
      .getByRole("button", { name: "签名并提交复核", exact: true })
      .isDisabled(),
  );
  await dialog
    .getByRole("button", { name: "上传并存证复核报告", exact: true })
    .click();
  await uploadFile(page, {
    name: "复核报告-" + id + ".txt",
    bytes: Buffer.from("Synthetic signed review for " + id),
  });
  await dialog
    .locator("textarea")
    .fill("复检确认短时异常未影响质量，批准继续运输");
  await dialog
    .getByRole("button", { name: "签名并提交复核", exact: true })
    .click();
  await dialog.waitFor({ state: "hidden", timeout: 90000 });
  await row.getByText("已复核", { exact: true }).waitFor();
  return row;
}
try {
  for (const role of ["farmer", "quality", "factory", "logistics", "shop"])
    pages[role] = await loginUI(browser, u[role]);
  const admin = await administrator();
  pages.admin = await loginUI(browser, admin);
  const farmer = pages.farmer,
    quality = pages.quality,
    factory = pages.factory,
    carrier = pages.logistics,
    shop = pages.shop;
  let batch, derived, inspection, current, row, dialog;
  if (previous) {
    batch = previousBatch;
    derived = (await call("/api/public/batches/" + previous.derivedId)).data;
    inspection = (await view(u.quality)).documents.find(
      (d) =>
        d.batchId === batch.id &&
        d.version === 2 &&
        d.type === "inspection_report",
    );
    checks.splice(0, checks.length, ...previous.checks);
    Object.assign(result, {
      batchId: batch.id,
      derivedId: derived.id,
      resumed: true,
    });
    console.log("RESUMED after completed five-stage flow and allocation");
  } else {
    await go(farmer, "supply");
    batch = await createBatch(farmer, u.farmer, {
      title: "前端场景联调 · 鲜果原料 " + stamp,
    });
    result.batchId = batch.id;
    check(
      "supplier creates a real pending-inspection raw batch",
      batch.status === "pending_inspection" &&
        !(batch.parents || []).length &&
        batch.quantity === 1000,
    );
    await screenshot(farmer, "supply");
    await go(quality, "quality");
    await refresh(quality);
    await confirmStage(quality, batch.id, "检验不合格", {
      name: "检验报告-v1-" + stamp + ".pdf",
      bytes: pdf,
    });
    current = (await view(u.quality)).batches.find((b) => b.id === batch.id);
    check(
      "failed inspection remains blocked for processing",
      current.status === "inspection_failed" &&
        (
          await call(
            "/api/workspace/prepare/process",
            { batchId: batch.id },
            u.factory,
            false,
          )
        ).code !== 200,
    );
    const v1 = current.lastReport;
    await confirmStage(quality, batch.id, "复检合格", {
      name: "检验报告-v2-" + stamp + ".pdf",
      bytes: pdf,
    });
    inspection = (await view(u.quality)).documents.find(
      (d) => d.name === "检验报告-v2-" + stamp + ".pdf",
    );
    check(
      "inline reinspection binds previous report and publishes a new version",
      inspection.previous === v1 &&
        inspection.version === 2 &&
        inspection.state === "anchored" &&
        (await view(u.quality)).batches.find((b) => b.id === batch.id)
          .status === "inspection_passed",
    );
    await go(factory, "processing");
    await refresh(factory);
    await confirmStage(factory, batch.id, "确认加工", {
      name: "加工记录-" + stamp + ".txt",
      bytes: Buffer.from("Synthetic processing record"),
    });
    check(
      "processor confirms using its own anchored document",
      (await view(u.factory)).batches.find((b) => b.id === batch.id).status ===
        "processed",
    );
    await go(carrier, "logistics");
    await refresh(carrier);
    await confirmStage(carrier, batch.id, "确认发运", {
      name: "发运凭证-" + stamp + ".txt",
      bytes: Buffer.from("Synthetic shipping record"),
    });
    check(
      "carrier dispatch enters transport stage",
      (await view(u.logistics)).batches.find((b) => b.id === batch.id)
        .status === "in_transit",
    );
    // Freeze is initiated by the backend from the signed, anchored measurement summary.
    await go(carrier, "documents");
    await carrier
      .getByRole("button", { name: "上传业务资料", exact: true })
      .click();
    dialog = carrier.getByRole("dialog", { name: "上传业务资料", exact: true });
    await select(
      carrier,
      field(dialog, "关联批次").locator(".el-select"),
      batch.id,
    );
    await select(
      carrier,
      field(dialog, "资料类型").locator(".el-select"),
      "冷链温度记录",
    );
    await dialog.locator("input[type=file]").setInputFiles({
      name: "invalid.csv",
      mimeType: "text/csv",
      buffer: Buffer.from("time,temperature\na,bad\n"),
    });
    await dialog
      .getByRole("button", { name: "加密上传并存证", exact: true })
      .click();
    await carrier
      .getByText("温度 CSV 包含空值或非法数字", { exact: true })
      .waitFor();
    check(
      "malformed measurements are rejected before storing",
      await dialog.isVisible(),
    );
    await uploadFile(carrier, {
      name: "冷链记录-" + stamp + ".csv",
      bytes: Buffer.from("time,temperature\na,3.2\nb,12.5\nc,4.1\n"),
    });
    check(
      "real anchored cold-chain measurement freezes batch",
      await poll(
        async () =>
          (await view(u.quality)).batches.find((b) => b.id === batch.id)
            .status === "frozen",
      ),
    );
    await go(shop, "sales");
    await refresh(shop);
    row = await boardRow(shop, batch.id);
    check(
      "frozen batch exposes exception handling and blocks receipt",
      (await row
        .getByRole("button", { name: "查看异常", exact: true })
        .count()) === 1 &&
        (await row
          .getByRole("button", { name: "确认销售接收", exact: true })
          .count()) === 0,
    );
    await go(quality, "cases");
    await refresh(quality);
    const cold = (await view(u.quality)).cases.find(
      (c) => c.batchId === batch.id && c.type === "temperature",
    );
    row = await reviewCase(quality, batch.id);
    await row.getByRole("button", { name: "复核解冻", exact: true }).click();
    await prompt(quality, "依据签名复核报告恢复运输");
    check(
      "independent signed review restores suspended transport",
      await poll(
        async () =>
          (await view(u.shop)).batches.find((b) => b.id === batch.id).status ===
          "in_transit",
      ),
    );
    check(
      "review persists document and transaction evidence",
      (await view(u.quality)).cases.find((c) => c.id === cold.id).reviewTxId
        ?.length === 64,
    );
    await refresh(shop);
    await confirmStage(shop, batch.id, "确认销售接收", {
      name: "销售接收凭证-" + stamp + ".txt",
      bytes: Buffer.from("Synthetic sales reception record"),
    });
    current = (await call("/api/public/batches/" + batch.id)).data;
    check(
      "one receipt confirmation completes the five-stage flow",
      current.status === "received" &&
        Object.keys(current.evidence).length === 3,
    );
    check(
      "separate sale action is rejected by the backend",
      (
        await call(
          "/api/workspace/prepare/sell",
          { batchId: batch.id },
          u.shop,
          false,
        )
      ).code !== 200,
    );
    row = await boardRow(shop, batch.id);
    check(
      "completed sales page has no second handover or shelf action",
      (await row
        .getByRole("button", { name: /确认交接|确认上架|确认销售接收/ })
        .count()) === 0,
    );
    await row.getByRole("button", { name: "详情", exact: true }).click();
    const drawer = shop.locator(".el-drawer");
    await drawer.getByText("销售接收完成", { exact: true }).waitFor();
    await screenshot(shop, "sales-detail");
    await drawer
      .getByRole("button", { name: "溯源与二维码", exact: true })
      .click();
    dialog = shop.getByRole("dialog", { name: "公开溯源" });
    await dialog.waitFor();
    check(
      "receipt detail creates an actual batch QR",
      (await dialog.locator("img").count()) === 1,
    );
    await dialog.locator(".el-dialog__headerbtn").click();
    await drawer.locator(".el-drawer__close-btn").click();
    // Processing balances and parent links are entered through the new UI.
    await go(factory, "processing");
    await refresh(factory);
    derived = await createBatch(factory, u.factory, {
      title: "前端联调 · 分装产品 " + stamp,
      parents: [batch.id],
      output: 90,
      input: 100,
      loss: 10,
    });
    result.derivedId = derived.id;
  }
  check(
    "derived product records input, output, loss and source allocation",
    derived.parents[0] === batch.id &&
      derived.quantity === 90 &&
      derived.lossQuantity === 10 &&
      (await view(u.factory)).batches.find((b) => b.id === batch.id)
        .allocatedQuantity === 100,
  );
  if (
    !previous?.checks.includes(
      "recall propagates to the UI-created derived product",
    )
  ) {
    // Owner approval, browser decryption, verification-only access and revocation.
    const reportName = inspection.name,
      reason = "联调阅读授权 " + stamp;
    await go(factory, "documents");
    await refresh(factory);
    if (!(await view(u.factory)).shares.some((r) => r.reason === reason))
      await requestAccess(factory, reportName, reason);
    await go(quality, "documents");
    await refresh(quality);
    row = await shareRow(quality, reason);
    if (
      await row.getByRole("button", { name: "批准访问", exact: true }).count()
    )
      await row.getByRole("button", { name: "批准访问", exact: true }).click();
    await row.getByText("已授权", { exact: true }).waitFor();
    await refresh(factory);
    row = await documentRow(factory, reportName);
    const downloadEvent = factory.waitForEvent("download", { timeout: 120000 });
    await row.getByRole("button", { name: "核验并解密", exact: true }).click();
    const download = await downloadEvent;
    check(
      "approved reader verifies and decrypts exact original bytes",
      fs.readFileSync(await download.path()).equals(pdf),
    );
    await go(shop, "documents");
    await refresh(shop);
    const verifyReason = "联调核验授权 " + stamp;
    if (!(await view(u.shop)).shares.some((r) => r.reason === verifyReason))
      await requestAccess(shop, reportName, verifyReason, "verify");
    await refresh(quality);
    row = await shareRow(quality, verifyReason);
    if (
      await row.getByRole("button", { name: "批准访问", exact: true }).count()
    )
      await row.getByRole("button", { name: "批准访问", exact: true }).click();
    await row.getByText("已授权", { exact: true }).waitFor();
    await refresh(shop);
    row = await documentRow(shop, reportName);
    await row.getByRole("button", { name: "核验证据", exact: true }).click();
    await shop
      .getByText("存证、密文摘要与发布者签名核验通过", { exact: true })
      .waitFor();
    check(
      "verify-only UI checks proof without offering decryption",
      (await row
        .getByRole("button", { name: "核验并解密", exact: true })
        .count()) === 0 &&
        (
          await call(
            "/api/workspace/documents/" + inspection.id + "/tickets",
            undefined,
            u.shop,
            false,
          )
        ).code !== 200,
    );
    await refresh(quality);
    row = await shareRow(quality, reason);
    await row.getByRole("button", { name: "撤销访问", exact: true }).click();
    const confirm = quality.locator(".el-message-box");
    await confirm.getByRole("button", { name: /^(确定|确认|OK)$/ }).click();
    await row.getByText("已撤销", { exact: true }).waitFor({ timeout: 120000 });
    await refresh(factory);
    row = await documentRow(factory, reportName);
    check(
      "revoked access removes decryption and rejects fresh tickets",
      (await row
        .getByRole("button", { name: "核验并解密", exact: true })
        .count()) === 0 &&
        (
          await call(
            "/api/workspace/documents/" + inspection.id + "/tickets",
            undefined,
            u.factory,
            false,
          )
        ).code !== 200,
    );
    await screenshot(quality, "documents");
    // An unrelated user may report a problem, then the assigned inspector recalls the lineage.
    const outsider = await loginUI(browser, f.outsider);
    await go(outsider, "cases");
    await outsider
      .getByRole("button", { name: "反馈质量问题", exact: true })
      .click();
    dialog = outsider.getByRole("dialog", {
      name: "反馈质量问题",
      exact: true,
    });
    await field(dialog, "批次溯源码").locator("input").fill(batch.id);
    await dialog.locator("textarea").fill("前端联调包装问题 " + stamp);
    await dialog.getByRole("button", { name: "提交反馈", exact: true }).click();
    await dialog.waitFor({ state: "hidden" });
    check(
      "quality feedback does not grant the unrelated user batch access",
      !(await view(f.outsider)).batches.some((b) => b.id === batch.id),
    );
    await go(quality, "cases");
    await refresh(quality);
    await quality
      .getByPlaceholder("搜索异常或批次号")
      .fill("前端联调包装问题 " + stamp);
    row = quality
      .locator(".el-table__row:visible")
      .filter({ hasText: "前端联调包装问题 " + stamp });
    await row.getByRole("button", { name: "确认召回", exact: true }).click();
    await prompt(quality, "确认包装风险，召回本批次及下游分装产品");
    check(
      "recall propagates to the UI-created derived product",
      await poll(async () => {
        const d = (await call("/api/public/batches/" + derived.id)).data;
        return d.status === "recalled" && d.recallSource === batch.id;
      }),
    );
    await screenshot(quality, "cases");
  }
  // Admin tools read real storage/ledger/record data; public mobile follows parent links.
  await go(pages.admin, "operations");
  await pages.admin
    .getByRole("heading", { name: "实际运行统计", exact: true })
    .waitFor();
  check(
    "operations view probes all three connected storage nodes",
    (await pages.admin
      .locator(".nodes .el-tag")
      .filter({ hasText: "在线" })
      .count()) === 3,
  );
  await screenshot(pages.admin, "operations");
  await go(pages.admin, "records");
  await pages.admin
    .locator(".workspace > section.panel:visible .filter-bar .el-select")
    .first()
    .click();
  await pages.admin
    .getByRole("option", { name: "协作批次", exact: true })
    .click();
  await pages.admin.locator(".el-table__row:visible").first().waitFor();
  check(
    "record search presents business states and a usable archive",
    (await pages.admin
      .getByRole("button", { name: "查看档案", exact: true })
      .count()) > 0,
  );
  await pages.admin.goto(frontend + "/#/blockchain-explorer");
  await pages.admin
    .getByRole("heading", { name: "每一笔记录，都有链上依据。", exact: true })
    .waitFor();
  await pages.admin.locator(".explorer-block-strip > a").first().click();
  await pages.admin.getByRole("heading", { name: /区块内交易/ }).waitFor();
  check(
    "ledger view reads actual blocks and links real transactions",
    (await pages.admin
      .locator(".explorer-facts")
      .getByText("区块哈希", { exact: true })
      .count()) === 1,
  );
  await screenshot(pages.admin, "ledger");
  const mobile = await browser.newPage({
    viewport: { width: 390, height: 844 },
    isMobile: true,
  });
  mobile.on("pageerror", (e) => errors.push(e.message));
  await mobile.goto(frontend + "/#/batch/" + derived.id);
  await mobile
    .getByText("此批次涉及召回，请联系销售方处理。", { exact: true })
    .waitFor();
  check(
    "mobile public trace has no horizontal overflow",
    await mobile.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await screenshot(mobile, "public-mobile");
  await mobile
    .getByRole("link", { name: batch.id, exact: true })
    .first()
    .click();
  await mobile
    .getByRole("heading", { name: batch.title, exact: true })
    .waitFor();
  check(
    "public parent navigation reloads the requested source batch",
    await mobile
      .getByRole("heading", { name: batch.title, exact: true })
      .isVisible(),
  );
  const mobileSigned = await loginUI(browser, u.shop, {
    viewport: { width: 390, height: 844 },
    isMobile: true,
  });
  await go(mobileSigned, "sales");
  await boardRow(mobileSigned, batch.id);
  check(
    "mobile workspace keeps wide tables inside the page",
    await mobileSigned.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await screenshot(mobileSigned, "workspace-mobile");
  check(
    "all scenario pages ran without browser runtime exceptions",
    errors.length === 0,
  );
  result.checks = [...new Set(checks)];
  result.passed = result.checks.length;
  result.finished = new Date().toISOString();
  console.log(
    JSON.stringify({
      passed: result.passed,
      output,
      batchId: batch.id,
      derivedId: derived.id,
    }),
  );
} catch (e) {
  result.failure = e.message;
  for (const [role, page] of Object.entries(pages)) {
    try {
      await screenshot(page, "failure-" + role);
    } catch {}
  }
  throw e;
} finally {
  fs.writeFileSync(output, JSON.stringify(result, null, 2));
  await browser.close();
}
