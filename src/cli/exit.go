package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/term"

	"multi-wallet-cli/infra/i18n"
)

const defaultBinaryName = "multi-wallet-cli"

func binaryName() string {
	if len(os.Args) == 0 {
		return defaultBinaryName
	}
	name := filepath.Base(os.Args[0])
	if name == "" || name == "." || name == string(filepath.Separator) {
		return defaultBinaryName
	}
	return name
}

// WaitForExit pauses until Enter is pressed when stdin is a terminal, so a
// console opened by double-clicking the binary stays visible after an error.
func WaitForExit() {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return
	}
	fmt.Fprintln(os.Stderr, i18n.T("app.press_enter"))
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}
