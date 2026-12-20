// A behavioural interface (WSL-T-0037): a Go interface with a method per
// method signature and a getter and setter per data property; a class that
// satisfies it without saying 'implements' (its field gets a getter and a
// setter); a value of a base class of a hierarchy passed as the interface,
// which holds the subclass's object; and an object literal implementing
// it, a struct of its own.

interface Shape {
    label: string;
    area(): number;
}

class Square {
    label = "square";
    constructor(readonly side: number) {}
    area(): number {
        return this.side * this.side;
    }
}

abstract class Round {
    label = "round";
    abstract area(): number;
}

class Circle extends Round {
    constructor(readonly r: number) {
        super();
    }
    area(): number {
        return 3 * this.r * this.r;
    }
}

function describe(s: Shape): string {
    s.label += "!";
    return `${s.label} ${s.area()}`;
}

const round: Round = new Circle(2);
const unit: Shape = {
    label: "unit",
    area() {
        return 1;
    },
};
const shapes: Shape[] = [new Square(3), round, unit];
for (const s of shapes) {
    console.log(describe(s), s === round, s instanceof Circle);
}
console.log(shapes);
