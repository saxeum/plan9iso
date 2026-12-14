// send9 - send one line to the 9front serial console, paced byte by byte so
// the emulated UART FIFO does not overflow and drop characters.
//
//	send9 'go build -o orchat orchat.go'
//	send9 -delay 15ms 'ls -l'
//
// Then read the result from the serial log.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	delay := flag.Duration("delay", 15*time.Millisecond, "delay between bytes")
	fifo := flag.String("fifo", "/tmp/serin", "console input fifo")
	flag.Parse()

	line := flag.Arg(0)
	if line == "" {
		fmt.Fprintln(os.Stderr, "usage: send9 [-delay d] 'command'")
		os.Exit(1)
	}
	line += "\n"

	f, err := os.OpenFile(*fifo, os.O_WRONLY, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "send9:", err)
		os.Exit(1)
	}
	defer f.Close()
	for _, b := range []byte(line) {
		if _, err := f.Write([]byte{b}); err != nil {
			fmt.Fprintln(os.Stderr, "send9:", err)
			os.Exit(1)
		}
		time.Sleep(*delay)
	}
}
