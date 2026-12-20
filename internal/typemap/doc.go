// Package typemap maps TypeScript types to their Go representations, as
// decided in .vloom/WSL-A-0003.md: for example number to float64, string to
// a Go string holding WTF-8, T[] to *rt.Array[T], and T | undefined to
// rt.Opt[T].
package typemap
