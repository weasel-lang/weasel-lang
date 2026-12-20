// WSL2006: the Function constructor is denied, with or without new.
// @expect WSL2006 @line 4
// @expect WSL2006 @line 5
new Function("return 1");
Function("return 2");
