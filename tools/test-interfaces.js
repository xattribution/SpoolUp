// The list of interfaces (public/grid.js): Classic first, an unknown choice falls back to it.
const test = require("node:test");
const assert = require("node:assert");
const path = require("node:path");

const fresh = () => {
  const file = path.join(__dirname, "..", "public", "grid.js");
  delete require.cache[require.resolve(file)];
  return require(file).DeckInterfaces;
};
const draw = () => ({ render() {}, dispose() {} });

test("the first interface registered is the one a device starts with", () => {
  const I = fresh();
  assert.strictEqual(I.get("anything"), null);
  I.register({ id: "classic", name: "Classic", render: draw });
  I.register({ id: "deadfront", name: "Deadfront", render: draw });
  assert.deepStrictEqual(I.list(), [{ id: "classic", name: "Classic" }, { id: "deadfront", name: "Deadfront" }]);
  assert.strictEqual(I.get("deadfront").id, "deadfront");
  assert.strictEqual(I.get(null).id, "classic");
  assert.strictEqual(I.get("one-that-was-removed").id, "classic");
});

test("an interface needs an id and a render function, and an id is used once", () => {
  const I = fresh();
  assert.throws(() => I.register({ id: "Bad Id", render: draw }));
  assert.throws(() => I.register({ id: "x" }));
  I.register({ id: "classic", render: draw });
  assert.throws(() => I.register({ id: "classic", render: draw }));
  assert.strictEqual(I.list()[0].name, "classic");
});

test("a hidden interface can be shown by its id and stays off the list", () => {
  const I = fresh();
  I.register({ id: "classic", name: "Classic", render: draw });
  I.register({ id: "deadfront", name: "Deadfront", hidden: true, render: draw });
  assert.deepStrictEqual(I.list(), [{ id: "classic", name: "Classic" }]);
  assert.strictEqual(I.get("deadfront").id, "deadfront");
});
