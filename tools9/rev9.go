// rev9 - reverse command server that runs ON 9front.
//
// QEMU user networking lets the guest reach the host (10.0.2.2) but not vice
// versa, so the guest dials OUT and we drive it from there.  Protocol is
// length-prefixed and binary-safe:
//
//	client -> guest:  uint32 len, then len bytes of an rc(1) command line
//	guest  -> client: uint32 len, then len bytes of combined output
//
// It reconnects forever, so a broken link heals itself.
package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"time"
)

const cmdTimeout = 60 * time.Second

func main() {
	addr := os.Getenv("REVHOST")
	if addr == "" {
		addr = "10.0.2.2:27182"
	}
	for {
		if err := session(addr); err != nil {
			fmt.Fprintln(os.Stderr, "rev9:", err)
		}
		time.Sleep(2 * time.Second)
	}
}

func session(addr string) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	fmt.Fprintln(os.Stderr, "rev9: connected to", addr)
	r := bufio.NewReader(conn)
	var hdr [4]byte
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(hdr[:])
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return err
		}
		out := run(string(body))
		binary.BigEndian.PutUint32(hdr[:], uint32(len(out)))
		if _, err := conn.Write(hdr[:]); err != nil {
			return err
		}
		if _, err := conn.Write(out); err != nil {
			return err
		}
	}
}

func run(cmd string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, "/bin/rc", "-c", cmd)
	// Capture to a temp file, not a pipe: a backgrounded grandchild keeps a
	// pipe open after the shell exits and blocks the read (Plan 9 cannot
	// invalidate the inherited fd), but a file has no such owner.
	tmp, terr := os.CreateTemp("", "rev9")
	if terr != nil {
		return []byte("rev9: " + terr.Error())
	}
	defer os.Remove(tmp.Name())
	c.Stdout = tmp
	c.Stderr = tmp
	// Drop exported rc function definitions (fn#*) from the environment;
	// /bin/rc re-parses them at startup and prints syntax-error noise.
	env := os.Environ()
	clean := env[:0]
	for _, kv := range env {
		if len(kv) >= 3 && kv[:3] == "fn#" {
			continue
		}
		clean = append(clean, kv)
	}
	c.Env = clean
	err := c.Run()
	tmp.Seek(0, io.SeekStart)
	o, _ := io.ReadAll(tmp)
	tmp.Close()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		o = append(o, []byte(fmt.Sprintf("\n[timeout after %s]\n", cmdTimeout))...)
	case err != nil:
		o = append(o, []byte(fmt.Sprintf("\n[exit: %v]\n", err))...)
	}
	if len(o) == 0 {
		o = []byte("(no output)\n")
	}
	return o
}
