// Acceptance against real Docker, Fabric, MySQL, IPFS and Chromium. No mocks.
import fs from "node:fs";
import crypto from "node:crypto";
import { execFileSync } from "node:child_process";
import { chromium, login, view } from "./acceptance-lib.mjs";
import {
  loginUI,
  go as workspaceGo,
  ready as workspaceReady,
} from "./frontend-lib.mjs";
const base = process.env.TEST_URL || "http://localhost:19090";
const checks = [],
  screenshots = [],
  errors = [];
function check(name, condition) {
  if (!condition) throw new Error(name);
  checks.push(name);
  console.log("PASS " + name);
}
async function api(path, body, status = 200) {
  const response = await fetch(base + "/api/explorer/" + path, {
    method: body === undefined ? "GET" : "POST",
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  check(
    "HTTP " + status + " " + path.split("?")[0],
    response.status === status,
  );
  const value = await response.json();
  return value.data;
}
async function synced() {
  const deadline = Date.now() + 240000;
  while (Date.now() < deadline) {
    try {
      const r = await fetch(base + "/api/explorer/summary");
      const v = (await r.json()).data;
      if (v?.synced) return v;
    } catch {
      /* Server may be restarting. */
    }
    await new Promise((r) => setTimeout(r, 1500));
  }
  throw new Error("Ledger index did not synchronize");
}
const hash = (value) => crypto.createHash("sha256").update(value).digest("hex");
function der(tag, bytes) {
  const n = bytes.length;
  return Buffer.concat([
    Buffer.from([
      tag,
      ...(n < 128 ? [n] : n < 256 ? [0x81, n] : [0x82, n >> 8, n & 255]),
    ]),
    bytes,
  ]);
}
function blockHash(b) {
  let h = BigInt(b.blockNumber).toString(16);
  if (h.length % 2) h = "0" + h;
  if (parseInt(h.slice(0, 2), 16) >= 128) h = "00" + h;
  return hash(
    der(
      0x30,
      Buffer.concat([
        der(2, Buffer.from(h, "hex")),
        der(4, Buffer.from(b.previousHash, "hex")),
        der(4, Buffer.from(b.dataHash, "hex")),
      ]),
    ),
  );
}
const summary = await synced();
check(
  "complete index and honest summary counts",
  summary.indexedBlocks === summary.height &&
    summary.totalTransactions ===
      summary.validTransactions +
        summary.invalidTransactions +
        summary.unknownTransactions,
);
const all = [];
for (let page = 1; all.length < summary.height; page++)
  all.push(...(await api("blocks?size=50&page=" + page)).items);
all.reverse();
check(
  "all blocks use Fabric DER header hashes",
  all.every((b) => blockHash(b) === b.blockHash),
);
check(
  "entire indexed hash chain is continuous",
  all.every(
    (b, i) =>
      b.blockNumber === i && (!i || b.previousHash === all[i - 1].blockHash),
  ),
);
check(
  "ledger tip equals real QSCC chain information",
  all.at(-1).blockHash === summary.currentBlockHash,
);
const privateKeys = [
  "actor",
  "wallet",
  "signature",
  "payload",
  "documents",
  "encrypted",
  "keyBytes",
  "ownerPublicKey",
];
check(
  "public projection excludes private payloads",
  all.every((b) =>
    b.transactions.every((t) => privateKeys.every((k) => !(k in t))),
  ),
);
for (const category of [
  "supply",
  "quality",
  "processing",
  "logistics",
  "sales",
]) {
  const p = await api("transactions?category=" + category);
  check(
    "actual business category " + category,
    p.total > 0 && p.items.every((t) => t.category === category),
  );
}
const derived = all.flatMap((b) => b.transactions).filter((t) => t.derived);
check(
  "derived product batches belong to processing",
  derived.length > 0 && derived.every((t) => t.category === "processing"),
);
const newest = (await api("transactions?size=1")).items[0];
check(
  "transaction deep lookup",
  (await api("transactions/" + newest.txId)).txHash === newest.txHash,
);
for (const q of [newest.txId, String(newest.blockNumber), all.at(-1).blockHash])
  check(
    "unified search " + q.slice(0, 8),
    !!(await api("search?q=" + q)).record,
  );
const list = await api("anchors?size=50");
check(
  "anchor list contains latest valid versions only",
  list.items.length > 0 &&
    new Set(list.items.map((t) => t.anchor.id)).size === list.items.length &&
    list.items.every((t) => t.valid),
);
const updated = list.items.find((t) => t.anchor.epoch > 1);
check("historical updated anchors exist", !!updated);
const history = await api("anchors/" + updated.anchor.id);
check(
  "anchor version history retains earlier roots",
  history.versions.total > 1 &&
    history.latest.anchor.epoch === updated.anchor.epoch,
);
await api("blocks/-1", undefined, 400);
await api("blocks/1junk", undefined, 400);
await api("transactions/not-a-transaction", undefined, 400);
await api("blocks?size=999", undefined, 400);
await api("transactions?category=bad", undefined, 400);
await api("transactions?status=bad", undefined, 400);
await api(
  "search?q=" + encodeURIComponent("';DROP TABLE users;"),
  undefined,
  400,
);
await api("transactions/" + "0".repeat(64), undefined, 404);
check(
  "old explorer API retired",
  (await fetch(base + "/blockchain/info")).status === 404,
);

const fixture = JSON.parse(
  fs.readFileSync(
    process.env.STAGE1_RESULT || "tmp/implementation/stage1-result.json",
    "utf8",
  ),
);
const quality = fixture.users.quality;
await login(quality);
const workspace = await view(quality);
const document = workspace.documents.find(
  (d) =>
    d.state === "anchored" && d.owner === workspace.me.id && d.size < 200000,
);
check("authorized document exists for real IPFS proof", !!document);
const bundleResponse = await fetch(
  base + "/api/workspace/documents/" + document.id + "/bundle",
  { headers: { Authorization: "Bearer " + quality.token } },
);
const bundle = (await bundleResponse.json()).data;
check("authorized bundle fetched from IPFS", !!bundle?.document?.fields);
const proof = {
  txId: bundle.anchor.txId,
  fields: bundle.document.fields,
  proof: bundle.document.proof,
};
check(
  "real Merkle proof matches live ledger",
  (await api("verify", proof)).matched,
);
check(
  "tampered object rejected",
  !(
    await api("verify", {
      ...proof,
      fields: proof.fields.map((v, i) => (i === 0 ? "tampered" : v)),
    })
  ).matched,
);
check(
  "wrong storage BID rejected",
  !(
    await api("verify", {
      ...proof,
      fields: proof.fields.map((v, i) => (i === 12 ? "wrong-BID" : v)),
    })
  ).matched,
);
await api("verify", { ...proof, fields: proof.fields.slice(1) }, 400);
await api("verify", { ...proof, proof: [{ hash: "bad", left: false }] }, 400);
const nonAnchor = all
  .flatMap((b) => b.transactions)
  .find((t) => t.txId && t.valid && !t.anchor);
await api("verify", { ...proof, txId: nonAnchor.txId }, 400);

const browser = await chromium.launch({
  headless: true,
  executablePath:
    process.env.CHROME_PATH ||
    "C:/Program Files/Google/Chrome/Application/chrome.exe",
});
try {
  const context = await browser.newContext({
    viewport: { width: 1500, height: 1060 },
    timezoneId: "Asia/Shanghai",
  });
  const page = await context.newPage();
  page.setDefaultTimeout(30000);
  page.on("pageerror", (e) => errors.push(e.message));
  async function ready() {
    await page
      .locator(".explorer-sync")
      .getByText("账本索引已同步", { exact: true })
      .waitFor();
    await page
      .locator(".explorer-body > .el-loading-mask")
      .waitFor({ state: "hidden" });
  }
  async function go(path) {
    await page.goto(base + "/#/blockchain-explorer" + path);
    await ready();
  }
  async function screenshot(name) {
    const p = "tmp/implementation/explorer-" + name + ".png";
    await page.screenshot({ path: p, fullPage: true, animations: "disabled" });
    screenshots.push(p);
  }
  await go("");
  check(
    "anonymous public homepage works",
    await page
      .getByRole("heading", { name: "每一笔记录，都有链上依据。" })
      .isVisible(),
  );
  await screenshot("desktop");
  check(
    "five business stage links displayed",
    (await page.locator(".explorer-stages > a").count()) === 5,
  );
  await page.locator(".explorer-stages > a").nth(1).click();
  await ready();
  check(
    "stage navigation filters quality transactions",
    page.url().includes("category=quality"),
  );
  const txLink = page.locator(".transactions-table tbody .full-id").first();
  check(
    "full transaction identifier stays on one line",
    (await txLink.evaluate((e) => getComputedStyle(e).whiteSpace)) === "nowrap",
  );
  await txLink.click();
  await ready();
  check(
    "transaction has own detail page",
    await page
      .getByRole("heading", { name: "交易详情", exact: true })
      .isVisible(),
  );
  await page.reload();
  await ready();
  check(
    "transaction deep link survives reload",
    await page
      .locator(".explorer-facts")
      .getByText("提交 MSP", { exact: true })
      .isVisible(),
  );
  check(
    "no nested transaction dialogs",
    (await page.locator(".el-dialog:visible").count()) === 0,
  );
  await go("/blocks");
  await page.locator(".ledger-table tbody a").first().click();
  await ready();
  check(
    "block shows transactions inline",
    await page.getByRole("heading", { name: /区块内交易/ }).isVisible(),
  );
  await screenshot("block");
  await go("/anchor/" + updated.anchor.id);
  check(
    "anchor history visible",
    await page.getByRole("heading", { name: /锚定版本历史/ }).isVisible(),
  );
  await screenshot("anchor");
  await go("/verify");
  await page.locator("#proof-input").fill(JSON.stringify(proof));
  await page.getByRole("button", { name: /核验链上承诺/ }).click();
  await page.getByRole("heading", { name: "证明与链上根承诺一致" }).waitFor();
  check("browser verifies real proof", true);
  await screenshot("proof");
  await page.locator("#proof-input").fill("{broken");
  await page.getByRole("button", { name: /核验链上承诺/ }).click();
  await page
    .getByRole("alert")
    .getByText("请输入有效的 JSON 证明数据")
    .waitFor();
  check("invalid JSON has clear error", true);
  await page.setViewportSize({ width: 390, height: 844 });
  await go("");
  await screenshot("mobile");
  check(
    "mobile homepage has no horizontal page overflow",
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth + 1,
    ),
  );
  await go("/transactions");
  check(
    "mobile transactions scroll inside table",
    await page
      .locator(".ledger-table-scroll")
      .evaluate((e) => e.scrollWidth > e.clientWidth),
  );
  check(
    "mobile table does not widen page",
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth + 1,
    ),
  );
  const authSource = fs.readFileSync(
    "application/web/src/utils/auth.js",
    "utf8",
  );
  const key = authSource.match(/const TokenKey = ['"]([^'"]+)/)?.[1];
  if (key) {
    await context.addCookies([
      { name: key, value: "expired-token", domain: "localhost", path: "/" },
    ]);
    await go("");
    check(
      "public access works with expired login token",
      !page.url().includes("/login"),
    );
  }
  const signed = await loginUI(browser, quality);
  signed.on("pageerror", (e) => errors.push(e.message));
  await workspaceGo(signed, "documents");
  await workspaceReady(signed);
  await signed.getByPlaceholder("搜索资料名称或批次号").fill(document.name);
  const row = signed
    .locator(".document-center .el-table__row")
    .filter({
      has: signed.getByRole("button", { name: "导出核验证明", exact: true }),
    })
    .first();
  const downloaded = signed.waitForEvent("download");
  await row.getByRole("button", { name: "导出核验证明", exact: true }).click();
  const file = await downloaded,
    exported = JSON.parse(fs.readFileSync(await file.path(), "utf8"));
  check(
    "authorized browser exports only proof fields",
    Object.keys(exported).sort().join(",") === "fields,proof,txId" &&
      exported.fields.length === 16,
  );
  check(
    "exported proof verifies against actual ledger",
    (await api("verify", exported)).matched,
  );
  await signed.screenshot({
    path: "tmp/implementation/explorer-proof-export.png",
    fullPage: true,
  });
  screenshots.push("tmp/implementation/explorer-proof-export.png");
  check("browser has no runtime errors", errors.length === 0);
  const before = await synced();
  execFileSync("docker", ["restart", "fabric-trace-app"], { stdio: "pipe" });
  const after = await synced();
  check(
    "restart resumes persisted index without duplicates",
    after.totalTransactions >= before.totalTransactions &&
      after.indexedBlocks === after.height &&
      (await api("blocks/" + (before.height - 1))).blockHash ===
        before.currentBlockHash,
  );
  fs.writeFileSync(
    "tmp/implementation/explorer-acceptance.json",
    JSON.stringify(
      {
        checked: new Date().toISOString(),
        checks,
        screenshots,
        errors,
        height: after.height,
        transactions: after.totalTransactions,
        derivedBatches: derived.length,
        anchorVersions: after.anchorVersions,
      },
      null,
      2,
    ),
  );
  console.log("Explorer acceptance passed: " + checks.length + " checks.");
} finally {
  await browser.close();
}
