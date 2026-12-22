package rt

// Tuples: generated code represents a tuple type [A, B] by a struct with a
// field per element, which describes itself as an object does (Object, with
// ObjectType.Tuple). The functions that take a JavaScript value see it as the
// array it is in JavaScript.

// TupleLen returns n, the number of elements of the tuple t, which generated
// code knows: it lowers t.length, evaluating t.
func TupleLen[T any](t *T, n float64) float64 { return n }

// jsTuple is a tuple as an arrayLike. Two of them are == if they are the
// same tuple.
type jsTuple struct {
	o Object
	t *ObjectType
}

func (t jsTuple) isNil() bool      { return t.t == nil }
func (t jsTuple) jsLen() int       { return len(t.t.Props) }
func (t jsTuple) jsElem(i int) any { return t.o.JSProp(i) }
