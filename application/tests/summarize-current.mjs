import fs from "node:fs";
const dir = "tmp/implementation/",
  read = (name) =>
    JSON.parse(
      fs.readFileSync(dir + name + ".json", "utf8").replace(/^\uFEFF/, ""),
    );
const run = read("current-run"),
  started = Date.parse(run.started);
const names = [
  "stage1",
  "stage2",
  "stage2-faults",
  "frontend-flow",
  "stage3-security-performance",
  "hardening-1",
  "hardening-2",
  "hardening-3",
  "hardening-4",
  "hardening-5",
  "frontend-governance",
  "frontend-views",
  "frontend-feedback",
  "mysql-hardening",
];
const reports = names.map((name) => {
  const path = dir + name + "-result.json",
    r = read(name + "-result");
  if (
    !r.passed ||
    r.failure ||
    r.errors?.length ||
    fs.statSync(path).mtimeMs < started
  )
    throw new Error("Missing, failed, or stale report: " + name);
  return {
    name,
    passed: r.passed,
    checks: r.checks,
    notApplicable: r.notApplicable || [],
  };
});
const summary = {
  suite: run.suite,
  started: run.started,
  finished: new Date().toISOString(),
  totalChecks: reports.reduce((n, r) => n + r.passed, 0),
  frontendChecks: reports
    .filter((r) => r.name.startsWith("frontend-"))
    .reduce((n, r) => n + r.passed, 0),
  reports,
};
fs.writeFileSync(
  dir + "current-acceptance-summary.json",
  JSON.stringify(summary, null, 2),
);
console.log(
  JSON.stringify({
    totalChecks: summary.totalChecks,
    frontendChecks: summary.frontendChecks,
    output: dir + "current-acceptance-summary.json",
  }),
);
