export declare const plain: (x: number, y: string) => boolean;
export declare const optional: (x?: number) => void;
export declare const rest: (...xs: number[]) => void;
export declare const generic: <T>(x: T) => T;
export declare const withThis: (this: string) => void;
export declare const overloaded: { (x: number): void; (x: string): void };
export declare const ctor: new () => object;
export declare const point: { x: number; y: number };
export declare const dict: { [key: string]: number };
