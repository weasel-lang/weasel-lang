package rt

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRunNormal(t *testing.T) {
	stdout, stderr := captureOutput(t)
	code := run(func() {
		ConsoleLog("hello")
		ConsoleError("warn")
	})
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout.String() != "hello\n" || stderr.String() != "warn\n" {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}

func TestRunTrap(t *testing.T) {
	stdout, stderr := captureOutput(t)
	code := run(func() {
		ConsoleLog("before")
		NewArray(1.0).Set(5, 2)
		ConsoleLog("after")
	})
	if code != TrapExitCode {
		t.Errorf("exit code = %d, want %d", code, TrapExitCode)
	}
	if stdout.String() != "before\n" {
		t.Errorf("stdout = %q, want %q", stdout, "before\n")
	}
	if want := "weasel: runtime error: array index 5 out of range for a write (length 1)\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

// TestRunTrapPosition checks that a trap with a position reports it on a
// line of its own.
func TestRunTrapPosition(t *testing.T) {
	_, stderr := captureOutput(t)
	code := run(func() { panic(&Trap{Msg: "boom", Pos: "main.ts:7"}) })
	if want := "weasel: runtime error: boom\n    at main.ts:7\n"; code != TrapExitCode || stderr.String() != want {
		t.Errorf("exit code %d, stderr %q; want %d, %q", code, stderr, TrapExitCode, want)
	}
}

func TestRunOtherPanic(t *testing.T) {
	stdout, _ := captureOutput(t)
	boom := errors.New("boom")
	defer func() {
		if r := recover(); r != boom {
			t.Errorf("recovered %v, want the original panic", r)
		}
		if stdout.String() != "flushed\n" {
			t.Errorf("stdout = %q, want the output flushed before the panic", stdout)
		}
	}()
	run(func() {
		ConsoleLog("flushed")
		panic(boom)
	})
	t.Error("run returned after a non-trap panic")
}

// mainHelperEnv selects a program body when the test binary runs itself as a
// child process in TestMainExit.
const mainHelperEnv = "RT_TEST_MAIN_BODY"

func TestMain(m *testing.M) {
	switch os.Getenv(mainHelperEnv) {
	case "":
		os.Exit(m.Run())
	case "ok":
		Main(func() {
			ConsoleLog("out", 1.0)
			ConsoleError("err", true)
		})
	case "trap":
		Main(func() {
			ConsoleLog("partial")
			None[float64]().Value()
		})
	case "panic":
		Main(func() {
			ConsoleLog("partial")
			panic("compiler bug")
		})
	}
	os.Exit(99) // Main must not return
}

// TestMainExit runs Main in a child process and checks its output and exit
// code.
func TestMainExit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		body           string
		code           int
		stdout, stderr string
	}{
		{"ok", 0, "out 1\n", "err true\n"},
		{"trap", TrapExitCode, "partial\n", "weasel: runtime error: read of an absent value (null or undefined)\n"},
		{"panic", 2, "partial\n", "panic: compiler bug"},
	} {
		cmd := exec.Command(exe, "-test.run=^$")
		cmd.Env = append(os.Environ(), mainHelperEnv+"="+c.body)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if code != c.code {
			t.Errorf("%s: exit code %d, want %d (stderr %q)", c.body, code, c.code, stderr.String())
		}
		if stdout.String() != c.stdout {
			t.Errorf("%s: stdout %q, want %q", c.body, stdout.String(), c.stdout)
		}
		if c.code == 2 {
			if !strings.HasPrefix(stderr.String(), c.stderr) || !strings.Contains(stderr.String(), "goroutine ") {
				t.Errorf("%s: stderr %q, want a Go panic with a stack", c.body, stderr.String())
			}
		} else if stderr.String() != c.stderr {
			t.Errorf("%s: stderr %q, want %q", c.body, stderr.String(), c.stderr)
		}
	}
}

func TestTrapf(t *testing.T) {
	defer func() {
		trap, ok := recover().(*Trap)
		if !ok {
			t.Fatal("Trapf did not panic with a *Trap")
		}
		var err error = trap
		if trap.Msg != "bad index 1.5" || err.Error() != "bad index 1.5" {
			t.Errorf("trap message %q, Error() %q", trap.Msg, err.Error())
		}
	}()
	Trapf("bad index %s", NumberToString(1.5))
}

func TestTDZ(t *testing.T) {
	if got := TDZ(1.5, true, "x"); got != 1.5 {
		t.Errorf("TDZ(1.5, true, \"x\") = %v", got)
	}
	defer func() {
		trap, ok := recover().(*Trap)
		if !ok {
			t.Fatal("TDZ did not panic with a *Trap")
		}
		if want := "ReferenceError: Cannot access 'y' before initialization"; trap.Msg != want {
			t.Errorf("trap message %q, want %q", trap.Msg, want)
		}
	}()
	TDZ("s", false, "y")
}
