// Real MySQL/Fabric acceptance. Requires Node 24; never resets the ledger.
import fs from "node:fs";
import crypto from "node:crypto";
const base = process.env.TEST_URL || "http://localhost:19090";
const prefix = "accept_" + Date.now();
const password = "TraceAcceptance2026!";
const checks = [];
function check(name, condition) {
  if (!condition) throw new Error("FAIL " + name);
  checks.push(name);
  console.log("PASS " + name);
}
async function call(path, input, user, expected = true) {
  const response = await fetch(base + path, {
    method: input === undefined ? "GET" : "POST",
    headers: {
      "Content-Type": "application/json",
      ...(user ? { Authorization: "Bearer " + user.token } : {}),
    },
    body: input === undefined ? undefined : JSON.stringify(input),
    signal: AbortSignal.timeout(180000),
  });
  const value = await response.json();
  if (expected && value.code !== 200)
    throw new Error(path + ": " + JSON.stringify(value));
  return value;
}
const view = async (user) =>
  (await call("/api/workspace", undefined, user)).data;
async function login(username, password) {
  const r = await call("/login", { username, password });
  return { username, password, token: r.jwt };
}
async function createUser(role) {
  const username = prefix + "_" + role;
  await call("/register", { username, password, userType: "平台管理员" });
  const user = await login(username, password);
  const info = await call("/getInfo", {}, user);
  check(
    role + ": registration cannot self-assign administrator",
    info.userType === "消费者",
  );
  const profile = await view(user);
  user.id = profile.me.id;
  const pair = crypto.generateKeyPairSync("ed25519");
  const raw = pair.privateKey.export({ type: "pkcs8", format: "der" });
  user.privateKey = raw.toString("base64");
  const publicKey = Buffer.from(
    pair.publicKey.export({ format: "jwk" }).x,
    "base64url",
  ).toString("base64");
  const salt = crypto.randomBytes(16),
    nonce = crypto.randomBytes(12);
  const key = crypto.pbkdf2Sync(password, salt, 600000, 32, "sha256");
  const cipher = crypto.createCipheriv("aes-256-gcm", key, nonce);
  cipher.setAAD(Buffer.from(user.id));
  const encrypted = Buffer.concat([
    cipher.update(raw),
    cipher.final(),
    cipher.getAuthTag(),
  ]);
  await call(
    "/api/workspace/identity",
    {
      publicKey,
      wallet: {
        version: 1,
        salt: salt.toString("base64"),
        nonce: nonce.toString("base64"),
        cipher: encrypted.toString("base64"),
      },
    },
    user,
  );
  check(
    role + ": client signing identity enrolled",
    (await view(user)).me.publicKey === publicKey,
  );
  return user;
}
async function command(user, action, input, expect = true) {
  const r = await call("/api/workspace/prepare/" + action, input, user, expect);
  if (!expect) return r;
  const signature = crypto
    .sign(
      null,
      Buffer.from(r.data.payload),
      crypto.createPrivateKey({
        key: Buffer.from(user.privateKey, "base64"),
        format: "der",
        type: "pkcs8",
      }),
    )
    .toString("base64");
  return (
    await call(
      "/api/workspace/commit",
      { commandId: r.data.commandId, signature },
      user,
    )
  ).data;
}
const credentials = JSON.parse(
  fs.readFileSync(
    new URL("../.runtime/bootstrap.json", import.meta.url),
    "utf8",
  ),
);
const admin = await login(credentials.username, credentials.password);
check(
  "bootstrap administrator authenticated",
  (await view(admin)).me.admin === true,
);
check(
  "anonymous workspace denied",
  (await call("/api/workspace", undefined, null, false)).code === 401,
);
const roles = ["farmer", "quality", "factory", "logistics", "shop"];
const users = {},
  organizations = {};
for (const role of roles) {
  const user = await createUser(role);
  users[role] = user;
  const org = (
    await call(
      "/api/workspace/manage/organization.create",
      {
        name: "验收企业_" + role + "_" + prefix,
        kind: role,
        license: "LICENSE-" + prefix + "-" + role,
      },
      user,
    )
  ).data;
  organizations[role] = org.id;
  check(role + ": enterprise awaits approval", org.status === "pending");
  check(
    role + ": cannot approve own enterprise",
    (
      await call(
        "/api/workspace/manage/organization.approve",
        { id: org.id },
        user,
        false,
      )
    ).code !== 200,
  );
  await call(
    "/api/workspace/manage/organization.approve",
    { id: org.id },
    admin,
  );
  check(
    role + ": approved membership active",
    (await view(user)).me.status === "active",
  );
}
const rejected = await createUser("rejected");
check("expired enterprise credential rejected", (await call("/api/workspace/manage/organization.create", {name:"到期企业",kind:"farmer",license:"EXPIRED",validUntil:"2000-01-01"},rejected,false)).code!==200);
const pendingOrg=(await call("/api/workspace/manage/organization.create",{name:"待补充资质企业_"+prefix,kind:"farmer",license:"REVIEW-"+prefix},rejected)).data;
await call("/api/workspace/manage/organization.reject",{id:pendingOrg.id,reason:"资质材料尚未核验完整"},admin);
check("rejected enterprise applicant may reapply",(await view(rejected)).me.org==="");
await call("/api/workspace/manage/member.join",{org:organizations.farmer},rejected);
await call("/api/workspace/manage/member.reject",{user:rejected.id,reason:"人员归属需要补充证明"},users.farmer);
check("member rejection clears pending affiliation",(await view(rejected)).me.status==="unaffiliated");
check("ordinary enterprise cannot renew credentials",(await call("/api/workspace/manage/organization.renew",{id:organizations.farmer,license:"RENEWED",validUntil:"2030-12-01"},users.farmer,false)).code!==200);
check("expired renewal cannot reactivate an enterprise",(await call("/api/workspace/manage/organization.renew",{id:organizations.farmer,license:"RENEWED",validUntil:"2000-01-01"},admin,false)).code!==200);
const futureExpiry=new Date(Date.now()+2*365*86400000).toISOString().slice(0,10);
await call("/api/workspace/manage/organization.renew",{id:organizations.farmer,license:"RENEWED-"+prefix,validUntil:futureExpiry},admin);
check("reviewer can update verified credential validity",(await view(users.farmer)).organizations.find(o=>o.id===organizations.farmer).validUntil===futureExpiry);
const participant = await createUser("employee");
await call(
  "/api/workspace/manage/member.join",
  { org: organizations.farmer },
  participant,
);
check("pending employee cannot read the enterprise roster",(await view(participant)).members.length===1);
check(
  "unapproved employee cannot create a batch",
  (await command(participant, "batch.create", {}, false)).code !== 200,
);
await call(
  "/api/workspace/manage/member.approve",
  { user: participant.id },
  users.farmer,
);
check(
  "enterprise manager can approve an employee",
  (await view(participant)).me.status === "active",
);
check(
  "employee cannot act as enterprise manager",
  (
    await call(
      "/api/workspace/manage/member.approve",
      { user: users.quality.id },
      participant,
      false,
    )
  ).code !== 200,
);
const input = {
  title: "三阶段验收苹果",
  origin: "陕西",
  quantity: 100,
  unit: "kg",
  minTemp: 0,
  maxTemp: 8,
  participants: organizations,
  parents: [],
};
const prepared = (
  await call("/api/workspace/prepare/batch.create", input, users.farmer)
).data;
check(
  "forged business signature rejected",
  (
    await call(
      "/api/workspace/commit",
      {
        commandId: prepared.commandId,
        signature: Buffer.alloc(64).toString("base64"),
      },
      users.farmer,
      false,
    )
  ).code !== 200,
);
const signed = crypto
  .sign(
    null,
    Buffer.from(prepared.payload),
    crypto.createPrivateKey({
      key: Buffer.from(users.farmer.privateKey, "base64"),
      format: "der",
      type: "pkcs8",
    }),
  )
  .toString("base64");
const committed = (
  await call(
    "/api/workspace/commit",
    { commandId: prepared.commandId, signature: signed },
    users.farmer,
  )
).data;
check(
  "signed batch creation committed on Fabric",
  committed.state === "committed" && committed.txId.length === 64,
);
const duplicate = (
  await call(
    "/api/workspace/commit",
    { commandId: prepared.commandId, signature: signed },
    users.farmer,
  )
).data;
check(
  "submission retry returns the original transaction",
  duplicate.txId === committed.txId,
);
const batch = (await view(users.farmer)).batches.find(
  (b) => b.title === input.title,
);
check(
  "five participants linked to one batch",
  Object.keys(batch.participants).length === 5 &&
    batch.status === "pending_inspection",
);
check(
  "assigned partner can see the batch",
  (await view(users.factory)).batches.some((b) => b.id === batch.id),
);
check(
  "processing before inspection rejected",
  (await command(users.factory, "process", { batchId: batch.id }, false))
    .code !== 200,
);
check(
  "farmer cannot approve inspection",
  (await command(users.farmer, "inspect.pass", { batchId: batch.id }, false))
    .code !== 200,
);
const outsider = await createUser("outsider");
const outsideOrg = (
  await call(
    "/api/workspace/manage/organization.create",
    {
      name: "无关质检企业_" + prefix,
      kind: "quality",
      license: "OUTSIDE-" + prefix,
    },
    outsider,
  )
).data;
await call(
  "/api/workspace/manage/organization.approve",
  { id: outsideOrg.id },
  admin,
);
check(
  "same-role outsider cannot see the batch",
  !(await view(outsider)).batches.some((b) => b.id === batch.id),
);
check(
  "same-role outsider cannot submit inspection",
  (await command(outsider, "inspect.pass", { batchId: batch.id }, false))
    .code !== 200,
);
check(
  "legacy write endpoint cannot bypass cooperation rules",
  (await call("/uplink", {}, users.farmer, false)).code === 409,
);
const publicData = (await call("/api/public/batches/" + batch.id)).data;
check(
  "anonymous batch trace comes from the ledger",
  publicData.id === batch.id && publicData.events.length === 1,
);
check(
  "management operations audited",
  (await call("/api/workspace/audit", undefined, admin)).data.length >= 10,
);
const result = {
  baseUrl: base,
  passed: checks.length,
  checks,
  batchId: batch.id,
  organizations,
  users,
  employee: participant,
  outsider,
};
const output = process.argv[2] || "tmp/implementation/stage1-result.json";
fs.writeFileSync(output, JSON.stringify(result, null, 2));
console.log(
  JSON.stringify({ passed: checks.length, batchId: batch.id, output }),
);
