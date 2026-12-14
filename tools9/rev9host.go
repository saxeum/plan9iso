// rev9host - host side of the rev9 reverse channel.
//
//	Listens on TCP :27182 for the 9front guest (which dials out), and on a
//	Unix socket for local clients.  A client command is forwarded to the
//	guest, its combined output returned.  One guest connection is kept;
//	commands are serialised with a mutex.
package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"
)

type guest struct {
	mu   sync.Mutex
	conn net.Conn
	r    *bufio.Reader
}

var g guest

func main() {
	tcp := flag.String("tcp", "0.0.0.0:27182", "TCP listen for the guest")
	sock := flag.String("sock", "/tmp/rev9.sock", "unix socket for local clients")
	flag.Parse()

	os.Remove(*sock)
	l, err := net.Listen("unix", *sock)
	if err != nil {
		log.Fatal(err)
	}
	os.Chmod(*sock, 0666)

	go acceptGuest(*tcp)

	log.Print("host up; guest tcp ", *tcp, ", local socket ", *sock)
	for {
		c, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go serveClient(c)
	}
}

func acceptGuest(addr string) {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal("tcp listen: ", err)
	}
	for {
		c, err := l.Accept()
		if err != nil {
			log.Print("accept: ", err)
			continue
		}
		g.mu.Lock()
		g.conn, g.r = c, bufio.NewReader(c)
		g.mu.Unlock()
		log.Print("guest connected from ", c.RemoteAddr())
	}
}

func serveClient(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	line, err := r.ReadString('\n')
	if err != nil && line == "" {
		return
	}
	out, err := roundtrip(line)
	if err != nil {
		fmt.Fprintf(c, "rev9host: %v\n", err)
		return
	}
	c.Write(out)
}

func roundtrip(cmd string) ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conn == nil {
		return nil, fmt.Errorf("no guest connected")
	}
	var hdr [4]byte
	g.conn.SetDeadline(time.Now().Add(300 * time.Second))
	binary.BigEndian.PutUint32(hdr[:], uint32(len(cmd)))
	if _, err := g.conn.Write(hdr[:]); err != nil {
		g.conn = nil
		return nil, err
	}
	if _, err := g.conn.Write([]byte(cmd)); err != nil {
		g.conn = nil
		return nil, err
	}
	if _, err := io.ReadFull(g.r, hdr[:]); err != nil {
		g.conn = nil
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > 1<<22 {
		return nil, fmt.Errorf("bad length %d", n)
	}
	out := make([]byte, n)
	if _, err := io.ReadFull(g.r, out); err != nil {
		g.conn = nil
		return nil, err
	}
	return out, nil
}
