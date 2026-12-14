// serial9 - talk to a 9front serial console over a unix socket.
//
//	serial9 -sock /tmp/9front.sock              interactive (raw tty <-> socket)
//	serial9 -sock /tmp/9front.sock -login user:pass -run 'ls /'
//	serial9 -sock /tmp/9front.sock -run 'cat /dev/osversion'
//
// It opens the QEMU chardev unix socket, optionally logs in, sends a line,
// and prints output until the command seems finished.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

func main() {
	sock := flag.String("sock", "/tmp/9front.sock", "unix socket path of the serial chardev")
	login := flag.String("login", "", "user:password to log in with")
	run := flag.String("run", "", "command line to run, then print output and exit")
	timeout := flag.Duration("timeout", 20*time.Second, "how long to wait for output")
	flag.Parse()

	conn, err := net.Dial("unix", *sock)
	if err != nil {
		fmt.Fprintln(os.Stderr, "serial9: dial:", err)
		os.Exit(1)
	}
	defer conn.Close()

	if *run != "" {
		batch(conn, *login, *run, *timeout)
		return
	}
	interactive(conn)
}

// interactive connects the socket to stdin/stdout.
func interactive(conn net.Conn) {
	go func() {
		io.Copy(os.Stdout, conn)
		os.Exit(0)
	}()
	in := bufio.NewReader(os.Stdin)
	for {
		line, err := in.ReadString('\n')
		if line != "" {
			conn.Write([]byte(line))
		}
		if err != nil {
			return
		}
	}
}

// batch logs in (if requested), runs one command, prints output.
func batch(conn net.Conn, login, cmd string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	conn.SetReadDeadline(deadline)

	if login != "" {
		u, p, _ := strings.Cut(login, ":")
		send(conn, u)
		time.Sleep(500 * time.Millisecond)
		send(conn, p)
		time.Sleep(500 * time.Millisecond)
	}
	// send the command with a marker so we know when it's done
	send(conn, cmd+"; echo __SERIAL9_DONE__")

	buf := make([]byte, 4096)
	var out strings.Builder
	for time.Now().Before(deadline) {
		n, err := conn.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
			if strings.Contains(out.String(), "__SERIAL9_DONE__") {
				break
			}
		}
		if err != nil {
			break
		}
	}
	fmt.Print(out.String())
}

func send(conn net.Conn, s string) {
	conn.Write([]byte(s + "\n"))
}
