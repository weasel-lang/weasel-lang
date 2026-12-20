enum Color { Red, Green }

export declare const vAny: any;
export declare const vUnknown: unknown;
export declare const vNever: never;
export declare const vVoid: void;
export declare const vUndefined: undefined;
export declare const vNull: null;
export declare const vNumber: number;
export declare const vNumberLiteral: 1;
export declare const vString: string;
export declare const vStringLiteral: "a";
export declare const vTemplateLiteral: `id-${string}`;
export declare const vBoolean: boolean;
export declare const vBooleanLiteral: true;
export declare const vBigInt: bigint;
export declare const vBigIntLiteral: 1n;
export declare const vSymbol: symbol;
export declare const vEnum: Color;
export declare const vUnion: string | number;
export declare const vOptional: boolean | undefined;
export declare const vIntersection: { a: number } & { b: string };
export declare const vArray: number[];
export declare const vFunction: (x: number) => string;
export declare const vNonPrimitive: object;

export function identity<T>(value: T): T {
    return value;
}

export function key<T>(k: keyof T): keyof T {
    return k;
}
