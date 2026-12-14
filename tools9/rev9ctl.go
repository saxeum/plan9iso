// rev9ctl - send one command to the guest via rev9host and print the output.
//
//	rev9ctl 'ls /'
//
// If $REV9_LOG is set, every round-trip is appended there in a readable form
// so a viewer (e.g. an Herdr pane tailing it) shows all rev9 I/O.
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: rev9ctl 'command'")
		os.Exit(1)
	}
	cmd := os.Args[1]
	out, err := roundtrip(cmd)
	if os.Getenv("REV9_LOG") != "" {
		logIO(os.Getenv("REV9_LOG"), cmd, out, err)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "rev9ctl:", err)
		os.Exit(1)
	}
	os.Stdout.Write(out)
}

func roundtrip(cmd string) ([]byte, error) {
	c, err := net.Dial("unix", "/tmp/rev9.sock")
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if _, err := c.Write([]byte(cmd + "\n")); err != nil {
		return nil, err
	}
	return io.ReadAll(c)
}

func logIO(path, cmd string, out []byte, err error) {
	f, ferr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if ferr != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "\n\033[36m─── %s  ▶ %s\033[0m\n", time.Now().Format("15:04:05.000"), cmd)
	if err != nil {
		fmt.Fprintf(f, "\033[31m%v\033[0m\n", err)
		return
	}
	f.Write(out)
	if len(out) == 0 || out[len(out)-1] != '\n' {
		f.WriteString("\n")
	}
}
