// Programs that use tuples, maps, sets, dictionaries, iterables and the
// functions of Object together (WSL-I-0006).

// Word counts.
const text = "the quick brown fox jumps over the lazy dog the fox 7 2 7";
const countWords = (s: string): Record<string, number> => {
  const counts: Record<string, number> = {};
  for (const w of s.split(" ")) counts[w] = (counts[w] ?? 0) + 1;
  return counts;
};
const counts = countWords(text);
console.log(counts);
const best = Object.entries(counts).sort(([a, x], [b, y]) => y - x || (a < b ? -1 : 1)).slice(0, 4);
for (const [i, [w, n]] of best.entries()) console.log(`${i + 1}. ${w}: ${n}`);
console.log(`${Object.keys(counts).length} words, ${Object.values(counts).reduce((a, b) => a + b, 0)} in all`);

// Records grouped, indexed and joined.
interface Order { id: number; customer: string; items: [sku: string, count: number][]; note?: string }
const orders: Order[] = [
  { id: 3, customer: "ann", items: [["pen", 2], ["ink", 1]] },
  { id: 1, customer: "bob", items: [["pen", 1]] },
  { id: 2, customer: "ann", items: [["pad", 5], ["pen", 4]] },
];
const prices = new Map([["pen", 2], ["ink", 7.5], ["pad", 3]]);
const byCustomer = new Map<string, Order[]>();
for (const o of orders) {
  const list = byCustomer.get(o.customer);
  if (list) list.push(o);
  else byCustomer.set(o.customer, [o]);
}
const total = (o: Order): number => o.items.reduce((sum, [sku, n]) => sum + n * (prices.get(sku) ?? 0), 0);
const totals = Object.fromEntries(Array.from(byCustomer, ([c, os]) => [c, os.map(total).reduce((a, b) => a + b, 0)] as const));
console.log(totals);
const byId = Object.fromEntries(orders.map((o) => [o.id, o]));
console.log(Object.keys(byId), byId[2]?.customer);
const second = byId["2"];
if (second) second.note = "late";
for (const o of Object.values(byId)) console.log(o.id, Object.keys(o).join());
console.log(byId);

// Maps inverted, and sets compared.
const sold: Record<string, number[]> = {};
for (const o of orders) for (const [sku] of o.items) (sold[sku] ??= []).push(o.id);
const buyers = new Map<number, Set<string>>();
for (const [sku, ids] of Object.entries(sold)) {
  for (const id of ids) {
    const skus = buyers.get(id) ?? new Set<string>();
    buyers.set(id, skus.add(sku));
  }
}
console.log(sold, buyers);
const all = [...buyers.values()].reduce((a, b) => a.union(b), new Set<string>());
console.log(all, [...buyers].filter(([, s]) => s.isSubsetOf(new Set(["pen", "ink"]))).map(([id]) => id));
const inverse = Object.fromEntries(Array.from(prices, ([sku, price]) => [price, sku] as const));
console.log(inverse, new Map(Object.entries(inverse)));
for (const k in inverse) if (inverse[k] === "pad") delete inverse[k];
console.log("3" in inverse, Object.entries(inverse));
