package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/term"
)

func actionReader(in io.Reader, out io.Writer) func(string) (string, error) {
	if file, ok := in.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		return func(prompt string) (string, error) {
			key, err := terminalKey(file, out, prompt)
			if err != nil {
				return "", err
			}
			_, err = fmt.Fprintln(out, key)
			return key, err
		}
	}
	scanner := bufio.NewScanner(in)
	return func(prompt string) (string, error) {
		if _, err := io.WriteString(out, prompt); err != nil {
			return "", err
		}
		if !scanner.Scan() {
			return "q", scanner.Err()
		}
		return strings.ToLower(strings.TrimSpace(scanner.Text())), nil
	}
}

// Raw mode disables newline processing. Use it only for the single-line
// prompt and restore the terminal before echoing the choice.
func terminalKey(file *os.File, out io.Writer, prompt string) (key string, err error) {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(interrupt)
	fd := int(file.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, term.Restore(fd, state)) }()

	if _, err := io.WriteString(out, prompt); err != nil {
		return "", err
	}
	type result struct {
		key string
		err error
	}
	ready := make(chan result, 1)
	go func() {
		key, err := readKey(file)
		ready <- result{key, err}
	}()
	select {
	case <-interrupt:
		return "q", nil
	case r := <-ready:
		return r.key, r.err
	}
}

func readKey(in io.Reader) (string, error) {
	var b [1]byte
	escape := false
	for {
		_, err := io.ReadFull(in, b[:])
		if err == io.EOF {
			return "q", nil
		}
		if err != nil {
			return "", err
		}
		key := b[0]
		switch key {
		case '\x03', '\x04': // Ctrl-C, Ctrl-D
			return "q", nil
		case '\x1b':
			escape = true
			continue
		}
		// Cursor keys can end in A or D, both valid queue actions.
		if escape {
			escape = key == '[' || key == 'O' || key < '@'
			continue
		}
		if strings.ContainsRune("asdoqASDOQ", rune(key)) {
			return strings.ToLower(string(b[:])), nil
		}
	}
}
