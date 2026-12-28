import assert from "node:assert/strict";
import { test } from "node:test";
import { initial, reduce, statusOf } from "./state.js";

const play = (events) => events.reduce(reduce, initial);
const start = { type: "start", suspects: ["a", "b", "c", "d"] };

test("only a smaller passing set eliminates suspects", () => {
  const s = play([
    start,
    { type: "trial", set: [0], passed: false }, // Go omits false
    { type: "trial", set: [1, 2], passed: true },
    { type: "trial", set: [0, 1, 3], passed: true },
  ]);
  assert.deepEqual(s.live, [1, 2]);
  assert.equal(s.tried, 3);
  assert.equal(statusOf(s, 0), "out");
});

test("done marks the cause", () => {
  const s = play([start, { type: "done", verdict: "PROVEN", ok: 10, of: 10, set: [2] }]);
  assert.equal(statusOf(s, 2), "cause");
  assert.equal(statusOf(s, 1), "out");
});
