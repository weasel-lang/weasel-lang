// Package subset validates a TypeScript program against the language subset
// weasel-ts supports.
//
// It walks every node of the user's source files against an allow-list of
// supported node kinds and checker-type shapes, and applies explicit deny
// rules (any, eval, unchecked as, and the like). Anything not on the
// allow-list is reported as not supported yet rather than compiled by
// guesswork. Validation reports all diagnostics, not just the first.
package subset
