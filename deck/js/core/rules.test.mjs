// Runs data/alerts.tests.json through rules.js. The Go core runs the same file
// (internal/rules), so both implementations keep to one set of semantics.
//   node deck/js/core/rules.test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createEvaluator } from "./rules.js";

const data = (name) => JSON.parse(readFileSync(new URL("../../../data/" + name, import.meta.url), "utf8"));
const { cases } = data("alerts.tests.json");
const ruleset = { alerts: data("alerts.json").rules };

let failed = 0;
for (const c of cases) {
  try {
    const ev = createEvaluator(c.rules || ruleset[c.ruleset]);
    let state;
    c.steps.forEach((s, i) => {
      if (!s.same) state = s.state;
      const got = ev.step(state, s.t);
      const where = `step ${i} (t=${s.t})`;
      assert.equal(got.length, s.expect.length, `${where}: changes ${JSON.stringify(got.map((a) => [a.id, a.on]))}`);
      s.expect.forEach((want, j) => {
        for (const k in want) assert.deepEqual(got[j][k], want[k], `${where}, change ${j}: ${k}`);
      });
      if (s.active) assert.deepEqual(ev.active().map((a) => a.id), s.active, `${where}: active`);
    });
  } catch (e) {
    failed++;
    console.error(`FAIL ${c.name}: ${e.message}`);
  }
}
console.log(`${cases.length - failed}/${cases.length} alert rule cases pass`);
if (failed) process.exit(1);
