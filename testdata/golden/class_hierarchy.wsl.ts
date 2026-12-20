// A hierarchy's generated Go next to a class without subclasses (Point),
// which keeps the plain *Point and direct calls. Shape is the root: its
// struct holds self, typed as the hierarchy's interface IShape, which
// lists the members that dispatch (area, abstract; describe, which Square
// overrides) and rt.Object, as the hierarchy is printed. A subclass embeds
// its base; initShape runs Shape's constructor on the part of a subclass's
// object that is a Shape (super(…)), followed by the subclass's field
// initializers. this.area() in a base method dispatches through self;
// super.describe() calls Shape's directly; instanceof and the narrowing to
// Circle go through asCircle; JSSelf lets the runtime print a *Shape as
// the object's own class.

class Point {
    constructor(public x: number, public y: number) {}
    norm(): number {
        return Math.abs(this.x) + Math.abs(this.y);
    }
}

abstract class Shape {
    constructor(public name: string, public at: Point) {}
    abstract area(): number;
    describe(): string {
        return this.name + " of area " + this.area() + " at " + this.at.norm();
    }
}

class Circle extends Shape {
    constructor(public r: number) {
        super("circle", new Point(0, 0));
    }
    area(): number {
        return 3 * this.r * this.r;
    }
}

class Square extends Shape {
    side = 2;
    area(): number {
        return this.side * this.side;
    }
    override describe(): string {
        return "a square: " + super.describe();
    }
}

const shapes: Shape[] = [new Circle(1), new Square("sq", new Point(1, -2))];
for (const s of shapes) {
    console.log(s.describe());
    if (s instanceof Circle) {
        console.log("radius", s.r);
    }
}
console.log(shapes, new Point(3, 4).norm());
