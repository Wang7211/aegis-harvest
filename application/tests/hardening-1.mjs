import fs from "node:fs";
import {
  base,
  checks,
  check,
  fixture,
  call,
  view,
  command,
  prepared,
  commit,
  cryptoBrowser,
  upload,
  stageEvidence,
} from "./acceptance-lib.mjs";
const f = await fixture(),
  u = f.users,
  { browser, crypt } = await cryptoBrowser();
const result = { baseUrl: base, checks },
  output = "tmp/implementation/hardening-1-result.json";
try {
  const title = "Evidence enforcement " + Date.now();
  await command(u.farmer, "batch.create", {
    title,
    origin: "Acceptance field",
    quantity: 100,
    unit: "kg",
    minTemp: 0,
    maxTemp: 8,
    participants: f.organizations,
    parents: [],
  });
  const batch = (await view(u.quality)).batches.find((b) => b.title === title);
  result.batchId = batch.id;
  const report = await upload(
    crypt,
    u.quality,
    batch.id,
    fs.readFileSync("application/tests/fixtures/inspection.pdf"),
  );
  await command(u.quality, "anchor.publish", { documents: [report.d.id] });
  await command(u.quality, "inspect.pass", {
    batchId: batch.id,
    reportId: report.d.id,
  });
  check(
    "processing without evidence rejected",
    (
      await call(
        "/api/workspace/prepare/process",
        { batchId: batch.id },
        u.factory,
        false,
      )
    ).code !== 200,
  );
  check(
    "inspection report cannot substitute a processing record",
    (
      await call(
        "/api/workspace/prepare/process",
        { batchId: batch.id, documentId: report.d.id },
        u.factory,
        false,
      )
    ).code !== 200,
  );
  const process = await upload(
    crypt,
    u.factory,
    batch.id,
    Buffer.from("Signed synthetic processing record"),
    { name: "processing.txt", type: "processing_record" },
  );
  check(
    "stored but unpublished processing record rejected",
    (
      await call(
        "/api/workspace/prepare/process",
        { batchId: batch.id, documentId: process.d.id },
        u.factory,
        false,
      )
    ).code !== 200,
  );
  await command(u.factory, "anchor.publish", { documents: [process.d.id] });
  await command(u.factory, "process", {
    batchId: batch.id,
    documentId: process.d.id,
  });
  check(
    "processing with anchored issuer evidence committed",
    (await view(u.factory)).batches.find((b) => b.id === batch.id).evidence
      .process === process.d.id,
  );
  for (const [role, action] of [
    ["logistics", "dispatch"],
    ["shop", "receive"],
  ]) {
    check(
      action + " without evidence rejected",
      (
        await call(
          "/api/workspace/prepare/" + action,
          { batchId: batch.id },
          u[role],
          false,
        )
      ).code !== 200,
    );
    const doc = await stageEvidence(crypt, u[role], batch.id, action);
    const p = await prepared(u[role], action, {
        batchId: batch.id,
        documentId: doc,
      }),
      event = JSON.parse(p.payload);
    check(
      action + " proof bound into signed event",
      event.data.evidence.fields[0] === doc &&
        event.data.evidence.fields[1] === batch.id &&
        !!event.data.evidence.ownerSignature,
    );
    await commit(u[role], p);
  }
  const current = (await call("/api/public/batches/" + batch.id)).data;
  check(
    "three mandatory evidence references retained after final sales reception",
    current.status === "received" &&
      Object.keys(current.evidence).length === 3 &&
      current.events.length === 5,
  );
  check(
    "retired separate sale cannot add another ledger event",
    (
      await call(
        "/api/workspace/prepare/sell",
        { batchId: batch.id },
        u.shop,
        false,
      )
    ).code !== 200,
  );
  result.passed = checks.length;
  result.finished = new Date().toISOString();
  console.log(
    JSON.stringify({ passed: checks.length, batchId: batch.id, output }),
  );
} finally {
  fs.writeFileSync(output, JSON.stringify(result, null, 2));
  await browser.close();
}
