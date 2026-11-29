import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import receipt from "../site/historical-case.mjs";

const evidence = JSON.parse(readFileSync(new URL("../examples/table-contract-check-observations.json", import.meta.url)));
const raw = evidence.builds.find(({ version }) => version === "0.4.0");

test("the historical example preserves each observed route, time and response", () => {
  assert.equal(receipt.schemaVersion, 1);
  assert.equal(receipt.target.subdir + "/" + receipt.target.filename, raw.basename);
  assert.equal(receipt.target.version, raw.version);
  assert.equal(receipt.target.label, "main");
  for (const [path, stage] of [["registry", "registry"], ["channel", "channel"], ["labelMain", "labelChannel"]]) {
    const expected = raw[path];
    const actual = receipt[stage];
    assert.equal(actual.url, expected.url);
    assert.equal(actual.observedAt.replace("Z", "+00:00"), expected.observedAt);
    assert.equal(actual.httpStatus, expected.status);
    assert.equal(actual.status, expected.status === 200 ? "observed" : "not_seen");
    if (expected.method === "HEAD") {
      assert.equal(actual.cacheStatus, expected.headers["CF-Cache-Status"]);
      assert.equal(actual.cacheAgeSeconds, expected.headers.Age ? Number(expected.headers.Age) : undefined);
    }
  }
  assert.deepEqual(receipt.registry.labels, raw.registry.distribution.labels);
  assert.equal(receipt.registry.sha256, raw.registry.distribution.sha256);
  assert.equal(receipt.index.status, "unchecked");
  assert.equal(receipt.index.snapshotSHA256, undefined);
});
