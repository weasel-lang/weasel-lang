// Command weasel compiles a subset of TypeScript 7.1 to Go and builds a
// native executable from it.
//
// Usage:
//
//	weasel check [-p project]
//	weasel build [-p project] [-gen-dir dir] [-o exe]
//	weasel run   [-p project] [-gen-dir dir] [-- args...]
//	weasel help
//
// The project is a tsconfig.json, or a directory that contains one; it
// defaults to the current directory. Its source file is a weasel source
// file, whose name ends in .wsl.ts. Flags may be written with one dash or
// two (-gen-dir or --gen-dir).
//
// check type-checks the program with tsc and validates it against the
// supported subset of TypeScript. build also compiles it: it writes a Go
// module to the generation directory (default .weasel/gen in the project's
// directory, replaced on every build) and runs go build, which writes the
// executable to -o (default: the entry file's name without .wsl.ts, in the
// current directory, as go build names its output). run builds the
// program into a temporary directory, runs it with the arguments after --,
// passing standard input, output and error through, and exits with the
// program's exit code.
//
// Diagnostics go to standard error, as file(line,col): error CODE: message,
// with file names relative to the current directory. check and build exit
// with 0 when there are no errors, 1 when the program has errors, and 2 on a
// usage error or an internal compiler error (a WSL9xxx diagnostic).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
)

func main() {
	os.Exit(weasel(context.Background(), os.Args[1:], &env{
		stdin:    os.Stdin,
		stdout:   os.Stdout,
		stderr:   os.Stderr,
		pipeline: driver.Default,
	}))
}

// env is what a weasel invocation works with. Tests substitute buffers for
// the standard streams and their own lowering for the pipeline's.
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	pipeline       driver.Pipeline
}

const usage = `weasel compiles a subset of TypeScript 7.1 to a native executable.

Usage:

	weasel <command> [flags]

Commands:

	check   type-check a project and validate it against the supported subset
	build   compile a project to a native executable
	run     build a project and run it
	help    print this help

Run 'weasel <command> -h' for a command's flags.
`

// exitUsage is the exit code for a usage error, as for an internal error.
const exitUsage = 2

// weasel runs the command line args and returns the exit code.
func weasel(ctx context.Context, args []string, e *env) int {
	if len(args) == 0 {
		fmt.Fprint(e.stderr, usage)
		return exitUsage
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "check":
		return check(ctx, args, e)
	case "build":
		return build(ctx, args, e)
	case "run":
		return run(ctx, args, e)
	case "help", "-h", "-help", "--help":
		fmt.Fprint(e.stdout, usage)
		return 0
	}
	fmt.Fprintf(e.stderr, "weasel: unknown command %q\n\n%s", cmd, usage)
	return exitUsage
}

// flags returns a flag set for a command, which writes its errors and help
// to e.stderr.
func flags(e *env, name, synopsis, description string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: weasel %s %s\n\n%s\n\nFlags:\n", name, synopsis, description)
		fs.PrintDefaults()
	}
	return fs
}

// parse parses a command's arguments. It returns the exit code to stop with,
// or -1 to go on: 0 if help was asked for, exitUsage on a usage error.
// Positional arguments are an error unless positional is set.
func parse(fs *flag.FlagSet, args []string, positional bool) int {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitUsage
	}
	if !positional && fs.NArg() > 0 {
		fmt.Fprintf(fs.Output(), "weasel %s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		fs.Usage()
		return exitUsage
	}
	return -1
}

const projectHelp = "the project: a tsconfig.json, or a directory that contains one"

func check(ctx context.Context, args []string, e *env) int {
	fs := flags(e, "check", "[-p project]",
		"Check type-checks the project with tsc and validates it against the\nsupported subset of TypeScript.")
	project := fs.String("p", ".", projectHelp)
	if code := parse(fs, args, false); code >= 0 {
		return code
	}
	ds := e.pipeline.Check(ctx, *project)
	report(e, ds)
	return driver.ExitCode(ds)
}

func build(ctx context.Context, args []string, e *env) int {
	fs := flags(e, "build", "[-p project] [-gen-dir dir] [-o exe]",
		"Build compiles the project to a native executable. It writes a Go module\n"+
			"to the generation directory, replacing what an earlier build left there,\n"+
			"and runs go build on it.")
	project := fs.String("p", ".", projectHelp)
	genDir := fs.String("gen-dir", "", "the generation directory (default "+driver.DefaultGenDir+" in the project's directory)")
	out := fs.String("o", "", "the executable (default: the entry file's name without .wsl.ts, in the current directory)")
	if code := parse(fs, args, false); code >= 0 {
		return code
	}
	_, ds := e.pipeline.Build(ctx, driver.BuildOptions{Project: *project, GenDir: *genDir, Output: *out})
	report(e, ds)
	return driver.ExitCode(ds)
}

func run(ctx context.Context, args []string, e *env) int {
	fs := flags(e, "run", "[-p project] [-gen-dir dir] [-- args...]",
		"Run builds the project, as build does but with the executable in a\n"+
			"temporary directory, and runs it with the arguments after --. Standard\n"+
			"input, output and error are the program's, and weasel exits with the\n"+
			"program's exit code. Diagnostics stop it before the program runs.")
	project := fs.String("p", ".", projectHelp)
	genDir := fs.String("gen-dir", "", "the generation directory (default "+driver.DefaultGenDir+" in the project's directory)")
	if code := parse(fs, args, true); code >= 0 {
		return code
	}

	tmp, err := os.MkdirTemp("", "weasel-run-")
	if err != nil {
		fmt.Fprintf(e.stderr, "weasel run: %v\n", err)
		return exitUsage
	}
	defer os.RemoveAll(tmp)
	res, ds := e.pipeline.Build(ctx, driver.BuildOptions{Project: *project, GenDir: *genDir, OutputDir: tmp})
	report(e, ds)
	if code := driver.ExitCode(ds); code != 0 {
		return code
	}
	return execute(res.Exe, fs.Args(), e)
}

// execute runs the program at exe with args and the env's standard streams,
// and returns its exit code; for a program killed by a signal, 128 plus the
// signal number, as shells report it.
func execute(exe string, args []string, e *env) int {
	cmd := exec.Command(exe, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = e.stdin, e.stdout, e.stderr

	// An interrupt from the terminal reaches the program too, which decides
	// what to do about it; weasel only waits for the program. A termination
	// request is passed on.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)

	if err := cmd.Start(); err != nil {
		fmt.Fprintf(e.stderr, "weasel run: %v\n", err)
		return exitUsage
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case sig := <-sigs:
				if sig == syscall.SIGTERM {
					cmd.Process.Signal(sig)
				}
			case <-done:
				return
			}
		}
	}()

	err := cmd.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return exit.ExitCode()
	}
	if err != nil {
		fmt.Fprintf(e.stderr, "weasel run: %v\n", err)
		return exitUsage
	}
	return 0
}

// report writes diagnostics to standard error, with file names relative to
// the current directory as tsc shows them.
func report(e *env, ds []diag.Diagnostic) {
	if len(ds) == 0 {
		return
	}
	cwd, err := os.Getwd()
	var b strings.Builder
	for _, d := range ds {
		if err == nil {
			d = d.RelativeTo(cwd)
		}
		b.WriteString(diag.Format(d))
		b.WriteByte('\n')
	}
	io.WriteString(e.stderr, b.String())
}
