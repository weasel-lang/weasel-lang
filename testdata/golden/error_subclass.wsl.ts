// Subclasses of Error (WSL-T-0036): the root of the hierarchy embeds
// rt.Error, which its constructor binds to the object and initializes at
// super(…); a class without a constructor takes the message as new
// Error(…) does. message and name read the embedded rt.Error, and
// this.name = … assigns it. A value of type Error holds the rt.Error inside
// the object, from which instanceof and narrowing recover the object with
// the class's cast function; a caught value is the object itself. Classes
// whose fields can be printed get the tables for the uncaught report.

class NotFound extends Error {
    constructor(public resource: string) {
        super(`${resource} not found`);
        this.name = "NotFound";
    }
}

class Gone extends NotFound {}

class Invalid extends TypeError {}

function find(path: string): string {
    if (path === "/old") {
        throw new Gone(path);
    }
    if (path === "") {
        throw new Invalid("empty path");
    }
    return path;
}

for (const path of ["/", "", "/old"]) {
    try {
        console.log(find(path));
    } catch (e) {
        if (e instanceof NotFound) {
            console.log(`${e}`, e.resource);
        } else if (e instanceof Error) {
            console.log(e.name, e.message, e instanceof Invalid);
        }
    }
}

const err: Error = new Gone("/x");
if (err instanceof Gone) {
    console.log(err.resource, err === new Gone("/x"));
}
throw err;
