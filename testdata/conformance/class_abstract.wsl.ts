// Abstract classes and template methods (WSL-T-0035): an abstract base
// whose render() calls protected hooks, abstract and not, that subclasses
// at two levels implement or override; an abstract method introduced below
// the root; arrays, optional values and parameters typed as the base;
// narrowing with instanceof to an abstract and a concrete subclass.

abstract class Doc {
    protected lines: string[] = [];
    constructor(protected readonly title: string) {}
    render(): string {
        this.lines = [];
        this.header();
        this.body();
        this.footer();
        return this.lines.join("\n");
    }
    protected header(): void { this.lines.push("# " + this.title); }
    protected abstract body(): void;
    protected footer(): void { this.lines.push("-- end of " + this.kind()); }
    abstract kind(): string;
}
abstract class TableDoc extends Doc {
    protected rows: number[][] = [];
    add(...row: number[]): this { this.rows.push(row); return this; }
    protected body(): void {
        for (const r of this.rows) {
            this.lines.push(this.formatRow(r));
        }
    }
    protected formatRow(r: number[]): string { return r.join(" | "); }
}
class CsvDoc extends TableDoc {
    kind(): string { return "csv"; }
    protected override formatRow(r: number[]): string { return r.join(","); }
    protected override footer(): void { super.footer(); this.lines.push("(" + this.rows.length + " rows)"); }
}
class PlainDoc extends TableDoc {
    kind(): string { return "plain"; }
}
class NoteDoc extends Doc {
    constructor(private note: string) { super("note"); }
    protected body(): void { this.lines.push(this.note); }
    kind(): string { return "note"; }
}
const reports: Doc[] = [
    new CsvDoc("numbers").add(1, 2, 3).add(4, 5),
    new PlainDoc("plain").add(7),
    new NoteDoc("hello"),
];
for (const r of reports) {
    console.log(r.render());
    console.log(r.kind(), r instanceof TableDoc, r instanceof CsvDoc);
}
console.log(reports);
function firstTable(rs: Doc[]): TableDoc | undefined {
    for (const r of rs) {
        if (r instanceof TableDoc) {
            return r;
        }
    }
    return undefined;
}
const t = firstTable(reports);
console.log(t?.kind(), t === reports[0]);
const none = firstTable([new NoteDoc("x")]);
console.log(none, none?.kind());
let opt: Doc | undefined = t;
console.log(opt instanceof CsvDoc, opt === t);
function describe(r?: Doc): string { return r === undefined ? "none" : r.kind(); }
console.log(describe(), describe(new PlainDoc("p")), describe(t));
const nullable: Doc | null = Math.random() > 2 ? null : new NoteDoc("n");
console.log(nullable instanceof NoteDoc, nullable instanceof TableDoc);
