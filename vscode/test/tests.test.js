// The test explorer reads reasonrd test's failures (plan 0051, G4).
const assert = require("assert");
const { failures } = require("../out/failures.js");
const out = [
  "--- FAIL: The office adds an owner with a code",
  "    src/contexts/Fleet/tests/owner.test.rr:12: then: Owner.Details(ownerId: lee) as admin matches (linked: true): linked is false",
  "ok\tsrc\ttests: 6",
].join("\n");
const f = failures(out, "/m").get("The office adds an owner with a code");
assert.ok(f, "the failure is read");
assert.strictEqual(f.file, "/m/src/contexts/Fleet/tests/owner.test.rr");
assert.strictEqual(f.line, 12);
assert.ok(f.message.includes("linked is false"));
console.log("tests.test.js: ok");
