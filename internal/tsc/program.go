package tsc

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/osvfs"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// Program is a TypeScript program loaded from a tsconfig.json.
//
// A Program and its Checker are not safe for concurrent use. Call Close when
// done with it, to release the type checker.
type Program struct {
	configFile tspath.RootedFilePath
	config     *tsoptions.ParsedCommandLine
	program    *compiler.Program

	checker     *Checker
	releaseDone func()
}

// Load reads the project at configPath and builds its program with the
// operating system's filesystem and the lib files bundled with the
// compiler.
//
// configPath names a tsconfig.json, or a directory that contains one (as
// tsc -p accepts). A relative path is resolved against the current
// directory.
//
// The diagnostics are, in this order:
//   - tsc's own diagnostics, collected and ordered as tsc reports them:
//     config file parsing, then syntactic; and only if there are no
//     syntactic errors, options and global; and only if there are none of
//     those either, semantic;
//   - WSL1001 for each compiler option the subset requires that is not
//     enabled;
//   - WSL1005 for each file of the project that is not a weasel source file
//     (see checkSourceFileNames);
//   - WSL1002 if the program has more than one user source file.
//
// The Program is nil only when no program could be built at all, for example
// when the tsconfig.json cannot be read; the diagnostics then say why. A
// non-nil Program may still come with errors: use diag.HasErrors to decide
// whether to go on.
func Load(ctx context.Context, configPath string) (*Program, []diag.Diagnostic) {
	configFile, d, ok := resolveConfigPath(configPath)
	if !ok {
		return nil, []diag.Diagnostic{d}
	}

	fs := bundled.WrapFS(osvfs.FS())
	parsed, errs := tsoptions.GetParsedCommandLineOfConfigFile(configFile, &core.CompilerOptions{}, nil, tsoptions.NewDefaultParseConfigHost(fs), nil)
	if len(errs) > 0 {
		// The file could not be read; tsc stops here too.
		return nil, convertDiagnostics(compiler.SortAndDeduplicateDiagnostics(errs))
	}
	if parsed == nil {
		return nil, []diag.Diagnostic{diag.Internal.Global("Cannot parse '%s'.", configFile.AsString())}
	}

	host := compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)
	program, err := compiler.NewProgram(ctx, compiler.ProgramOptions{
		ProgramConfig: compiler.ProgramConfig{Config: parsed},
		ProgramHosts:  compiler.ProgramHosts{Host: host},
	})
	if err != nil {
		return nil, []diag.Diagnostic{diag.Internal.Global("Cannot create the program for '%s': %v", configFile.AsString(), err)}
	}

	p := &Program{configFile: configFile, config: parsed, program: program}
	ds := p.tscDiagnostics(ctx)
	if err := ctx.Err(); err != nil {
		return nil, []diag.Diagnostic{diag.Internal.Global("Compilation of '%s' was cancelled: %v", configFile.AsString(), err)}
	}
	ds = append(ds, p.checkRequiredOptions()...)
	ds = append(ds, p.checkSourceFileNames()...)
	ds = append(ds, p.checkSingleFile()...)
	return p, ds
}

// resolveConfigPath turns the user's project path into the absolute path of
// a tsconfig.json.
func resolveConfigPath(configPath string) (tspath.RootedFilePath, diag.Diagnostic, bool) {
	if configPath == "" {
		return "", diag.InvalidProjectPath.Global("No project path was given."), false
	}
	abs, err := filepath.Abs(configPath)
	if err != nil {
		return "", diag.InvalidProjectPath.Global("Cannot resolve the project path '%s': %v", configPath, err), false
	}
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		abs = filepath.Join(abs, "tsconfig.json")
	}
	rooted, ok := tspath.TryRootedFilePathFromAbsolute(filepath.ToSlash(abs))
	if !ok {
		return "", diag.InvalidProjectPath.Global("Cannot resolve the project path '%s'.", configPath), false
	}
	return rooted, diag.Diagnostic{}, true
}

// tscDiagnostics collects tsc's diagnostics the way tsc itself does when it
// compiles a project, so that the result matches tsc's output.
func (p *Program) tscDiagnostics(ctx context.Context) []diag.Diagnostic {
	all := compiler.GetDiagnosticsOfAnyProgram(ctx, p.program, nil, false, p.program.GetBindDiagnostics, p.program.GetSemanticDiagnostics)
	return convertDiagnostics(compiler.SortAndDeduplicateDiagnostics(all))
}

// ConfigPath returns the absolute path of the program's tsconfig.json, with
// '/' separators.
func (p *Program) ConfigPath() string { return p.configFile.AsString() }

// Dir returns the directory of the program's tsconfig.json, with '/'
// separators. Diagnostics are usually shown relative to it.
func (p *Program) Dir() string { return p.configFile.Directory().AsString() }

// UserFiles returns the program's own source files: every source file that is
// not a declaration file (so neither lib files nor .d.ts files), in program
// order.
func (p *Program) UserFiles() []*ast.SourceFile {
	var files []*ast.SourceFile
	for _, f := range p.program.GetSourceFiles() {
		if !f.IsDeclarationFile {
			files = append(files, f)
		}
	}
	return files
}

// Checker returns the program's type checker. The first call acquires it from
// the program; Close releases it.
func (p *Program) Checker() *Checker {
	if p.checker == nil {
		c, done := p.program.GetTypeChecker(context.Background())
		p.checker = &Checker{c: c}
		p.releaseDone = done
	}
	return p.checker
}

// Close releases the type checker, if one was acquired. The Program and the
// Checker, Types, Symbols and Signatures obtained from it must not be used
// afterwards.
func (p *Program) Close() {
	if p.releaseDone != nil {
		p.releaseDone()
		p.releaseDone = nil
	}
	p.checker = nil
}

// strictFamily lists the options that strict: true turns on. Each of them can
// still be turned off individually, which the subset does not allow either.
// (alwaysStrict is not listed: tsc itself rejects alwaysStrict: false.)
var strictFamily = []struct {
	name  string
	value func(*core.CompilerOptions) core.Tristate
}{
	{"noImplicitAny", func(o *core.CompilerOptions) core.Tristate { return o.NoImplicitAny }},
	{"noImplicitThis", func(o *core.CompilerOptions) core.Tristate { return o.NoImplicitThis }},
	{"strictBindCallApply", func(o *core.CompilerOptions) core.Tristate { return o.StrictBindCallApply }},
	{"strictBuiltinIteratorReturn", func(o *core.CompilerOptions) core.Tristate { return o.StrictBuiltinIteratorReturn }},
	{"strictFunctionTypes", func(o *core.CompilerOptions) core.Tristate { return o.StrictFunctionTypes }},
	{"strictNullChecks", func(o *core.CompilerOptions) core.Tristate { return o.StrictNullChecks }},
	{"strictPropertyInitialization", func(o *core.CompilerOptions) core.Tristate { return o.StrictPropertyInitialization }},
	{"useUnknownInCatchVariables", func(o *core.CompilerOptions) core.Tristate { return o.UseUnknownInCatchVariables }},
}

// checkRequiredOptions reports WSL1001 for each required compiler option that
// is not enabled in the effective options (including those inherited through
// "extends").
//
// strict: true must be stated, although TypeScript 7 treats an unset strict as
// on: the requirement is part of the subset's definition, and stating it keeps
// the project's meaning the same under any tsc that reads it.
func (p *Program) checkRequiredOptions() []diag.Diagnostic {
	opts := p.program.Options()
	var ds []diag.Diagnostic
	if !opts.Strict.IsTrue() {
		ds = append(ds, p.optionDiagnostic("strict",
			"Compiler option 'strict' must be set to true: weasel-ts compiles only strictly checked programs."))
	}
	if !opts.NoUncheckedIndexedAccess.IsTrue() {
		ds = append(ds, p.optionDiagnostic("noUncheckedIndexedAccess",
			"Compiler option 'noUncheckedIndexedAccess' must be set to true: weasel-ts relies on index reads having type 'T | undefined'."))
	}
	if !opts.ExactOptionalPropertyTypes.IsTrue() {
		ds = append(ds, p.optionDiagnostic("exactOptionalPropertyTypes",
			"Compiler option 'exactOptionalPropertyTypes' must be set to true: weasel-ts relies on an optional property 'p?: T' being either missing or a 'T'."))
	}
	for _, o := range strictFamily {
		if o.value(opts).IsFalse() {
			ds = append(ds, p.optionDiagnostic(o.name,
				"Compiler option '%s' must not be set to false: weasel-ts requires every check that 'strict' enables.", o.name))
		}
	}
	return ds
}

// optionDiagnostic returns a WSL1001 diagnostic in the tsconfig.json. It points
// at the option's value if the file sets the option, else at the
// "compilerOptions" key, else at the start of the file.
func (p *Program) optionDiagnostic(option string, format string, args ...any) diag.Diagnostic {
	line, col := 1, 1
	if p.config.ConfigFile != nil {
		file := p.config.ConfigFile.SourceFile
		var node *ast.Node
		if prop := tsoptions.ForEachTsConfigPropArray(file, "compilerOptions", core.Identity); prop != nil {
			node = prop.Name()
			if prop.Initializer != nil && ast.IsObjectLiteralExpression(prop.Initializer) {
				value := tsoptions.ForEachPropertyAssignment(prop.Initializer.AsObjectLiteralExpression(), option,
					func(a *ast.PropertyAssignment) *ast.Node { return a.Initializer })
				if value != nil {
					node = value
				}
			}
		}
		if node != nil {
			line, col = nodePosition(file, node)
		}
	}
	return diag.RequiredOption.At(p.ConfigPath(), line, col, format, args...)
}

// SourceSuffix is the suffix of every weasel source file (WSL-A-0006). The
// file's real extension stays .ts, so tsc, Node.js and editors treat it as
// ordinary TypeScript.
const SourceSuffix = ".wsl.ts"

// checkSourceFileNames reports WSL1005 for each file of the project that is
// not a weasel source file: every source file of the program, the root files
// from the tsconfig's "files" and "include" and the files they import alike,
// except the lib files bundled with the compiler and the files found in
// node_modules (such as @types packages). Such a file is rejected if its name
// does not end in SourceSuffix, or if it is a declaration file (.d.ts, and
// .wsl.d.ts too): weasel programs do not have declaration files of their own
// yet, so one is rejected until it is needed (WSL-T-0041). The diagnostic is
// at the start of the file.
func (p *Program) checkSourceFileNames() []diag.Diagnostic {
	dir := p.Dir()
	var ds []diag.Diagnostic
	for _, f := range p.program.GetSourceFiles() {
		if p.program.IsLibFile(f) || p.program.IsSourceFileFromExternalLibrary(f) {
			continue
		}
		path := f.FileName().AsString()
		if strings.Contains(path, "/node_modules/") {
			continue
		}
		name := diag.Diagnostic{File: path}.RelativeTo(dir).File
		switch {
		case f.IsDeclarationFile:
			ds = append(ds, diag.NotWeaselSource.At(path, 1, 1,
				"'%s' is a declaration file, which weasel programs do not support yet: declare the types in a weasel source file, whose name ends in '%s'.",
				name, SourceSuffix))
		case !strings.HasSuffix(path, SourceSuffix) && strings.HasSuffix(path, ".ts"):
			ds = append(ds, diag.NotWeaselSource.At(path, 1, 1,
				"'%s' is not a weasel source file: weasel source files end in '%s'. Rename it to '%s'.",
				name, SourceSuffix, strings.TrimSuffix(name, ".ts")+SourceSuffix))
		case !strings.HasSuffix(path, SourceSuffix):
			ds = append(ds, diag.NotWeaselSource.At(path, 1, 1,
				"'%s' is not a weasel source file: weasel source files end in '%s'.",
				name, SourceSuffix))
		}
	}
	return ds
}

// checkSingleFile reports WSL1002 if the program has more than one user
// source file.
func (p *Program) checkSingleFile() []diag.Diagnostic {
	files := p.UserFiles()
	if len(files) <= 1 {
		return nil
	}
	dir := p.Dir()
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = diag.Diagnostic{File: f.FileName().AsString()}.RelativeTo(dir).File
	}
	return []diag.Diagnostic{diag.MultipleSourceFiles.Global(
		"The program has %d source files (%s), but weasel-ts supports only single-file programs.",
		len(files), strings.Join(names, ", "))}
}
