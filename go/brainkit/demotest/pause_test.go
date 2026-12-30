//go:build unix

package demotest

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

const (
	pausedCall = "DEMOTEST_PAUSED_CALL" // set in the process that is paused
	pauseLimit = 3 * time.Second        // of its call
)

// A machine that has run out of memory stops every process on it for a minute and more. A
// call in a paused process has not hung: it goes on where it was.
func TestAPauseIsNotAHang(t *testing.T) {
	if os.Getenv(pausedCall) != "" {
		inThePausedProcess(t)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAPauseIsNotAHang$", "-test.v")
	cmd.Env = append(os.Environ(), pausedCall+"=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	said := bufio.NewReader(out)
	var all strings.Builder
	for !strings.Contains(all.String(), "in mid-reply") {
		line, err := said.ReadString('\n')
		all.WriteString(line)
		if err != nil {
			t.Fatalf("it did not get to the pause: %v\n%s", err, all.String())
		}
	}
	if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	time.Sleep(pauseLimit + time.Second) // the pause itself: longer than the call may take
	if err := cmd.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(in, "go on\n")
	rest, _ := io.ReadAll(said)
	if err := cmd.Wait(); err != nil {
		t.Errorf("the call of a paused process: %v\n%s%s", err, all.String(), rest)
	}
}

func inThePausedProcess(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		if !strings.HasSuffix(t.Name(), "/gemini") {
			return // once is enough
		}
		hold := scripted.NewHold(1)
		c := d.dial(t, pauseLimit, d.Model(scripted.Script{{Chunks: []string{"One. ", "Two."}, Hold: hold}}))
		c.Begin("Count.")
		<-hold.Reached
		_, _ = os.Stdout.WriteString("in mid-reply\n")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		close(hold.Release)
		if got := c.Settle(); !slices.Equal(got.Spoken, []string{"One. Two."}) {
			t.Errorf("it said %q", got.Spoken)
		}
	})
}

// And a call that hangs is still found, with where it hangs.
func TestAHangIsFound(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		said := failures(t, func(t testing.TB) {
			hold := scripted.NewHold(0) // which nobody releases
			d.dial(t, 300*time.Millisecond, d.Model(scripted.Script{{Text: "Never.", Hold: hold}})).Says("Hi.")
		})
		if len(said) != 1 || !strings.Contains(said[0], "the step did not end ("+errHung.Error()) {
			t.Errorf("it is reported as %q", said)
		}
	})
}
