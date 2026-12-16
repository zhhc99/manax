package cli

import "os"

type colorRole uint8

const (
	colorSuccess colorRole = iota
	colorWarning
	colorError
	colorAlert
)

const colorReset = "\x1b[0m"

var semanticColors = [...]string{
	"\x1b[32m",   // success
	"\x1b[33m",   // warning
	"\x1b[31m",   // error
	"\x1b[1;31m", // alert
}

func paint(text string, role colorRole) string {
	return paintFor(os.Stdout, text, role)
}

func paintFor(out *os.File, text string, role colorRole) string {
	if text == "" || !colorEnabled(out) {
		return text
	}
	return semanticColors[role] + text + colorReset
}

func colorEnabled(out *os.File) bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok || os.Getenv("TERM") == "dumb" {
		return false
	}
	return isTerminal(out)
}
