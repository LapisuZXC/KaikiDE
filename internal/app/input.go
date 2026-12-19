package app

import (
	"bufio"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// Input is the user's side of an interactive command: where answers come from, and whether
// a person is there to give them. Commands that change files ask before acting only when
// Terminal is true and otherwise require an explicit --yes.
type Input struct {
	Reader   io.Reader
	Terminal bool
}

// stdinInput asks the kernel whether stdin is a terminal: a character-device check alone
// would also accept /dev/null, which nobody can answer from.
func stdinInput() Input {
	_, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS)
	return Input{Reader: os.Stdin, Terminal: err == nil}
}

// confirm prints question to w and reports whether the answer starts with y or Y.
func (in Input) confirm(w io.Writer, question string) bool {
	_, _ = io.WriteString(w, question)
	if in.Reader == nil {
		return false
	}
	line, _ := bufio.NewReader(in.Reader).ReadString('\n')
	answer := strings.TrimSpace(line)
	return strings.HasPrefix(answer, "y") || strings.HasPrefix(answer, "Y")
}
