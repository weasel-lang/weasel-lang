package rt

// Function stands for a function value where an object holds one that the
// program prints: a method or an arrow-function property of an object
// literal (WSL-T-0037), whose name and length the compiler knows, since the
// program cannot assign such a property. A generated JSProp returns it for
// the property; util.inspect prints it as [Function: name], and with
// showHidden (%o) also its length and name: [Function: m] { [length]: 0,
// [name]: 'm' }. JSON.stringify leaves such a property out.
type Function struct {
	// Name is the function's name property: "" for an anonymous one.
	Name string
	// Length is the function's length property: the number of its
	// parameters before the first one that is optional, has a default
	// value or is a rest parameter.
	Length int
}

// function formats the function value f (formatValue and formatRaw for a
// function, whose own properties, length and name, util.inspect lists only
// with showHidden).
func (c *inspector) function(f Function, recurseTimes int) string {
	base := "[Function (anonymous)]"
	if f.Name != "" {
		base = "[Function: " + f.Name + "]"
	}
	if !c.showHidden {
		return base
	}
	if recurseTimes > c.depth {
		return "[Function]"
	}
	recurseTimes++
	c.currentDepth = recurseTimes
	c.indentation += 2
	name := inspectString(f.Name, c.indentation)
	c.indentation -= 2
	output := []string{"[length]: " + inspectNumber(float64(f.Length)), "[name]: " + name}
	return c.reduceToSingleString(output, base, "{", "}", nil, recurseTimes)
}

// As returns x as a T, or T's zero value if x does not hold a T: the
// conversion of a value of a behavioural interface to an object of a
// class, where the checker has narrowed it so (x instanceof C).
func As[T any](x any) T {
	v, _ := x.(T)
	return v
}
