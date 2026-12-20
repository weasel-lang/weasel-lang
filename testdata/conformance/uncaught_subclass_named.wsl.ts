// An uncaught object of a subclass of a subclass of Error (WSL-T-0036)
// whose base assigns its name: Node.js reports it as "NotFound: …", not
// with the class's name, followed by its fields (of both classes, the
// base's first) after the stack trace. Thrown from a nested function after
// output.

class NotFound extends Error {
    constructor(public resource: string, public code = 404) {
        super(`${resource} not found`);
        this.name = "NotFound";
    }
}

class Gone extends NotFound {
    since = "2020";
    #reason = "deleted";
    constructor(resource: string) {
        super(resource, 410);
    }
    reason(): string {
        return this.#reason;
    }
}

function fetchPage(path: string): string {
    if (path === "/old") {
        throw new Gone(path);
    }
    return "<html>" + path + "</html>";
}

console.log(fetchPage("/"));
const g = new Gone("/x");
console.log(g.name, g.message, `${g}`, g.reason());
console.log(fetchPage("/old"));
