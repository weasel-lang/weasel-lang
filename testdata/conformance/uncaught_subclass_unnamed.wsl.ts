// An uncaught object of a subclass of a subclass of Error (WSL-T-0036)
// that keeps the inherited name: Node.js reports it as
// "Conflict [Error]: …", naming the class, followed by its fields. It is
// caught as an Error and rethrown.

class HttpError extends Error {
    status = 500;
}

class Conflict extends HttpError {
    constructor(public id: number) {
        super(`item ${id} exists`);
        this.status = 409;
    }
}

function insert(id: number): void {
    if (id > 2) {
        throw new Conflict(id);
    }
    console.log("inserted", id);
}

for (const id of [1, 2, 3]) {
    try {
        insert(id);
    } catch (e) {
        if (e instanceof Error) {
            console.log("rethrowing", e.name, e.message, e instanceof Conflict);
            throw e;
        }
    }
}
