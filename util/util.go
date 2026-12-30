/*
Package util provides various utility functions.
*/
package util

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

const (
	// ExitCodeProcessKilled is the exit code used if RunWithTimeout() killed the process for exceeding its timeout.
	ExitCodeProcessKilled = 137

	numSecondsPerMinute = 60
	numSecondsPerHour   = 60 * numSecondsPerMinute
	numSecondsPerDay    = 24 * numSecondsPerHour
	numSecondsPerWeek   = 7 * numSecondsPerDay

	killWaitDelay      = 10 * time.Second
	signalExitCodeBase = 128
	tabStopWidth       = 8
)

// SignalError is the cause given when a context is cancelled because the process received a signal.
type SignalError struct {
	Signal syscall.Signal
}

// Error returns a description of the signal that was received.
func (e SignalError) Error() string {
	return e.Signal.String() + " signal received"
}

// DisplayVersion prints the version of the application to stdout.
func DisplayVersion(app string) {
	fmt.Printf("%s version %s\n", app, buildVersion())
}

// buildVersion returns the commit date and short git revision that the Go toolchain embedded in the binary,
// or the module version if they are not available.
func buildVersion() string {
	const shortRevisionLen = 12

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}

	var revision, vcsTime string

	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.time":
			vcsTime = setting.Value
		}
	}

	commitTime, err := time.Parse(time.RFC3339, vcsTime)
	if revision == "" || err != nil {
		return info.Main.Version
	}

	return commitTime.Format("2006.01.02") + "-" + revision[:min(len(revision), shortRevisionLen)]
}

// FormatAge returns the age in a human readable format of the first 2 non-zero time units from weeks to seconds,
// or just the seconds if no higher time unit was above 0.
// This differs from duration.String() in that it also handles weeks and days.
func FormatAge(timestamp time.Time) string {
	const maxDateStrLen = 8

	var dateStr strings.Builder
	// Pre-allocate enough space for the string to avoid reallocations.
	dateStr.Grow(maxDateStrLen)

	duration := time.Since(timestamp).Round(time.Second)
	seconds := int(duration.Seconds())

	weeks := seconds / numSecondsPerWeek
	seconds -= weeks * numSecondsPerWeek

	days := seconds / numSecondsPerDay
	seconds -= days * numSecondsPerDay

	hours := seconds / numSecondsPerHour
	seconds -= hours * numSecondsPerHour

	minutes := seconds / numSecondsPerMinute
	seconds -= minutes * numSecondsPerMinute

	// When set to true, return as soon as the next non-zero time unit is set.
	var retNext bool

	if weeks > 0 {
		dateStr.WriteString(strconv.Itoa(weeks))
		dateStr.WriteByte('w')

		retNext = true
	}

	if days > 0 {
		dateStr.WriteString(strconv.Itoa(days))
		dateStr.WriteByte('d')

		if retNext {
			return dateStr.String()
		}

		retNext = true
	}

	if hours > 0 {
		dateStr.WriteString(strconv.Itoa(hours))
		dateStr.WriteByte('h')

		if retNext {
			return dateStr.String()
		}

		retNext = true
	}

	if minutes > 0 {
		dateStr.WriteString(strconv.Itoa(minutes))
		dateStr.WriteByte('m')

		if retNext {
			return dateStr.String()
		}
	}

	if retNext && seconds == 0 {
		return dateStr.String()
	}

	dateStr.WriteString(strconv.Itoa(seconds))
	dateStr.WriteByte('s')

	return dateStr.String()
}

// GetEnv returns the value of an environment variable as a string.
// If the value is not set, then the supplied default value will be returned instead.
func GetEnv(envVar, defaultValue string) string {
	if val, exists := os.LookupEnv(envVar); exists {
		return val
	}

	return defaultValue
}

// GetEnvBool returns the value of an environment variable as a boolean.
// If the value is not set, then the supplied default value will be returned instead.
func GetEnvBool(envVar string, defaultValue bool) bool {
	if val, exists := os.LookupEnv(envVar); exists {
		ret, err := strconv.ParseBool(val)
		if err == nil {
			return ret
		}
	}

	return defaultValue
}

// GetEnvInt returns the value of an environment variable as an integer.
// If the value is not set, then the supplied default value will be returned instead.
func GetEnvInt(envVar string, defaultValue int) int {
	if val, exists := os.LookupEnv(envVar); exists {
		ret, err := strconv.Atoi(val)
		if err == nil {
			return ret
		}
	}

	return defaultValue
}

// LastSplitItem splits a string into a slice based on a split character and returns the last item.
func LastSplitItem(str, splitChar string) string {
	result := strings.Split(str, splitChar)
	if len(result) > 0 {
		return result[len(result)-1]
	}

	return ""
}

// MarshalWithFields marshals a struct to JSON keeping only the specified fields.
func MarshalWithFields(v any, fields ...string) ([]byte, error) {
	rawJSON, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errMarshalValue, err)
	}

	var m map[string]any

	err = json.Unmarshal(rawJSON, &m)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnmarshalFields, err)
	}

	// Create a new map with only the fields we want to keep.
	filteredMap := make(map[string]any)
	for _, field := range fields {
		filteredMap[field] = m[field]
	}

	var bytes []byte

	bytes, err = json.Marshal(filteredMap)
	if err != nil {
		return bytes, fmt.Errorf("%w: %w", errMarshalFiltered, err)
	}

	return bytes, nil
}

// MarshalWithoutFields marshals a struct to JSON omitting one or more fields.
func MarshalWithoutFields(v any, omitFields ...string) ([]byte, error) {
	rawJSON, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errMarshalValue, err)
	}

	var m map[string]any

	err = json.Unmarshal(rawJSON, &m)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnmarshalFields, err)
	}

	// Remove the fields we want to omit.
	for _, field := range omitFields {
		delete(m, field)
	}

	var bytes []byte

	bytes, err = json.Marshal(m)
	if err != nil {
		return bytes, fmt.Errorf("%w: %w", errMarshalFiltered, err)
	}

	return bytes, nil
}

// RegexValue is a command line flag value that holds a compiled regex.
// It implements the pflag.Value interface.
type RegexValue struct {
	re *regexp.Regexp
}

// Regexp returns the compiled regex, or nil if the flag was not set.
func (r *RegexValue) Regexp() *regexp.Regexp {
	return r.re
}

// Set compiles s as a regex, returning an error if it is not valid.
func (r *RegexValue) Set(s string) error {
	re, err := regexp.Compile(s)
	if err != nil {
		return err //nolint:wrapcheck // pflag adds the flag name and value.
	}

	r.re = re

	return nil
}

// String returns the regex as it was given, or an empty string if the flag was not set.
func (r *RegexValue) String() string {
	if r.re == nil {
		return ""
	}

	return r.re.String()
}

// Type returns the name of the flag's value type, as shown in the help text.
func (r *RegexValue) Type() string { return "regex" }

// RunWithTimeout executes a command with a timeout.
// If the timeout is set to 0 then there is no timeout.
// Returns an integer suitable for use as an exit code, and an error.
func RunWithTimeout(ctx context.Context, timeout int, command string, args ...string) (int, error) {
	if timeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
		defer cancel()
	}

	process := exec.CommandContext(ctx, command, args...)
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr
	process.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	process.Cancel = func() error {
		return syscall.Kill(-process.Process.Pid, cancelSignal(ctx))
	}
	process.WaitDelay = killWaitDelay

	err := process.Run()
	if ctx.Err() != nil && process.Process != nil {
		killProcessGroup(process.Process.Pid)
	}

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ExitCodeProcessKilled, errCommandTimedOut
	}

	if err != nil {
		if exitError, ok := errors.AsType[*exec.ExitError](err); ok {
			return exitCodeOf(exitError), fmt.Errorf("process exited with error: %w", exitError)
		}

		return 1, fmt.Errorf("process run error: %w", err)
	}

	return 0, nil
}

// cancelSignal returns the signal to send to a command when its context is done: SIGKILL if it timed out, the signal
// that cancelled the context if there was one, or else SIGTERM.
func cancelSignal(ctx context.Context) syscall.Signal {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return syscall.SIGKILL
	}

	if sigErr, ok := errors.AsType[SignalError](context.Cause(ctx)); ok {
		return sigErr.Signal
	}

	return syscall.SIGTERM
}

// exitCodeOf returns the exit code of a command, or 128 plus the signal number if a signal killed it, as shells do.
func exitCodeOf(exitError *exec.ExitError) int {
	if status, ok := exitError.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return signalExitCodeBase + int(status.Signal())
	}

	return exitError.ExitCode()
}

// killProcessGroup kills any processes still left in a command's process group.
func killProcessGroup(pid int) {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if err != nil && !errors.Is(err, syscall.ESRCH) {
		log.Println("Failed to kill process:", err)
	}
}

// TerminalSize tries to return the character dimensions of the terminal.
// It works through all the standard file descriptors until they are exhausted.
// That's because if a descriptor is being redirected, the call to term.GetSize() will fail.
func TerminalSize() (int, int, error) {
	fds := []int{int(os.Stdout.Fd()), int(os.Stderr.Fd()), int(os.Stdin.Fd())}
	errs := make([]error, len(fds))

	for idx, fd := range fds {
		cols, rows, err := term.GetSize(fd)
		if err == nil {
			return cols, rows, nil
		}

		errs[idx] = fmt.Errorf("fd %d: %w", fd, err)
	}

	return 0, 0, fmt.Errorf("%w: %v", errTerminalSize, errs)
}

// TimeTaken is designed to be called via a defer statement to show elapsed time for things like functions/methods.
// e.g. put something like the this at the top of your function: `defer util.TimeTaken(time.Now(), "functionName")`.
func TimeTaken(start time.Time, name string) {
	fmt.Fprintf(os.Stderr, "%s took %s\n", name, time.Since(start))
}

// LineVisualWidth returns the visual width of a line with a string added taking tab stops into account.
// The line position of where the string is to be written is passed in since it affects the tabstop width at that point.
func LineVisualWidth(linePos int, str string) int {
	width := linePos

	for _, r := range str {
		if r == '\t' {
			width += tabStopWidth - (width % tabStopWidth)
		} else {
			width++
		}
	}

	return width
}

// WrapLine takes a string representing a single line and wraps it to a specified width.
// Any tab characters are handled based on the tabstop they'd pad out to.
func WrapLine(str string, width int) string {
	if len(str) == 0 {
		return ""
	}

	var currentLine, wrappedLine strings.Builder

	pos := 0
	prevWord := ""

	for word := range strings.SplitSeq(str, " ") {
		wordLength := len(word)

		// Preserve leading spaces which end up as empty words when split on a space.
		if wordLength == 0 {
			word = " "
		}

		// If the length of the current line + a space + the length of the word doesn't fit in the width, then
		// write out the current line, so that the word just read will start on a new line.
		// lineVisualWidth() is used since if a word contains tabs it will likely be visually wider.
		if pos > 0 && LineVisualWidth(pos+1, word) > width {
			wrappedLine.WriteString(currentLine.String() + "\n")
			currentLine.Reset()

			pos = 0
		}

		// Pad the new word with a leading space unless it is a space itself, or the previous word was a space.
		if pos > 0 && prevWord != " " && word != " " {
			currentLine.WriteString(" ")

			pos++
		}

		// If the word contains tabs, write it character by character incrementing pos as we go, except when we
		// get to a tab character where we increment pos by the number of characters to reach the next tabstop.
		if strings.ContainsRune(word, '\t') {
			for _, r := range word {
				currentLine.WriteRune(r)

				if r == '\t' {
					pos += tabStopWidth - (pos % tabStopWidth)
				} else {
					pos++
				}
			}
		} else {
			currentLine.WriteString(word)

			pos += wordLength
		}

		prevWord = word
	}

	// Add the last line we were working on.
	if pos > 0 {
		wrappedLine.WriteString(currentLine.String())
	}

	return wrappedLine.String()
}

// WrapTextToWidth takes paragraphs in a multi-line string and writes them into a string, wrapping before the specified
// width when possible, without breaking up words.
// It's not possible to wrap in time if a single word is longer than the width.
// Multiple lines of the paragraph are joined into the longest line that fits within the width before wrapping.
// Each paragraph in the multi-line string is represented by a blank line between them.
// The constructed string is then returned.
func WrapTextToWidth(width int, str string) string {
	// Get rid of an initial and final newlines on the string if it has them.
	str = strings.TrimPrefix(str, string('\n'))
	str = strings.TrimRight(str, string('\n'))

	// Produce an array of paragraphs joining multi-line paragraphs into a single line.
	var (
		paragraph  strings.Builder
		paragraphs []string
	)

	for line := range strings.SplitSeq(str, "\n") {
		if line != "" {
			// Add the line just read to the existing line since it is part of the same paragraph.
			if paragraph.Len() != 0 {
				paragraph.WriteString(" ")
			}

			paragraph.WriteString(line)
		} else {
			// When we encounter a blank line, we have completed a paragraph.
			paragraphs = append(paragraphs, paragraph.String())
			paragraph.Reset()
		}
	}
	// Add the last paragraph.
	if paragraph.Len() != 0 {
		paragraphs = append(paragraphs, paragraph.String())
	}

	// Format the paragraphs to the width we want.
	var finalStr strings.Builder

	lastParagraph := len(paragraphs) - 1
	for i, line := range paragraphs {
		finalStr.WriteString(WrapLine(line, width) + "\n")
		// Insert a newline between paragraphs to separate them.
		if i < lastParagraph {
			finalStr.WriteString("\n")
		}
	}

	return finalStr.String()
}
