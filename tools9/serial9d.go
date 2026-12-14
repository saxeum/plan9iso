// serial9d - persistent driver for a 9front serial console.
//
//	serial9d -sock /tmp/9front.sock -in /tmp/serin -out /tmp/serial.log
//
// It connects to the QEMU unix-socket chardev once and keeps it open, copying
// socket output to -out.  It reads commands from -in (a fifo opened O_RDWR, so
// it never sees EOF and writers never block).  Send a command with:
//
//	printf 'ls /\n' > /tmp/serin
//
// and read the result from /tmp/serial.log.
package main

import (
	"flag"
	"io"
	"log"
	"net"
	"os"
	"syscall"
)

func main() {
	sock := flag.String("sock", "/tmp/9front.sock", "unix socket path")
	in := flag.String("in", "/tmp/serin", "fifo to read commands from")
	out := flag.String("out", "/tmp/serial.log", "file to append console output to")
	flag.Parse()

	conn, err := net.Dial("unix", *sock)
	if err != nil {
		log.Fatal("dial: ", err)
	}
	defer conn.Close()

	// Open the input fifo O_RDWR: this keeps a reader attached for the life of
	// the process, so it never sees EOF and external writers never block.
	fin, err := os.OpenFile(*in, os.O_RDWR, 0)
	if err != nil {
		log.Fatal("open fifo: ", err)
	}
	fout, err := os.OpenFile(*out, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatal("open log: ", err)
	}

	// socket -> log
	go func() {
		if _, err := io.Copy(fout, conn); err != nil && err != syscall.EBADF {
			log.Print("copy out: ", err)
		}
	}()

	// fifo -> socket
	buf := make([]byte, 1024)
	for {
		n, err := fin.Read(buf)
		if n > 0 {
			if _, werr := conn.Write(buf[:n]); werr != nil {
				log.Print("write: ", werr)
				return
			}
		}
		if err != nil {
			log.Print("read fifo: ", err)
			return
		}
	}
}
