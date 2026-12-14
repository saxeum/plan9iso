// n9p - a small, self-contained 9P2000 client for driving a 9front guest.
//
// The guest serves its namespace with exportfs(4) over TCP; n9p speaks 9P to
// it directly, so a shell/editor on the host can browse and modify the guest's
// files without any other tooling (plan9port is only needed for a POSIX mount,
// see 9mount).
//
//	n9p ls   [-l] tcp!HOST!PORT PATH
//	n9p cat       tcp!HOST!PORT PATH
//	n9p write     tcp!HOST!PORT PATH      # stdin -> PATH (create or truncate)
//	n9p mkdir     tcp!HOST!PORT PATH
//	n9p rm        tcp!HOST!PORT PATH
//	n9p stat      tcp!HOST!PORT PATH
//
// HOST is the host running exportfs; PORT its listen port (e.g. the QEMU
// hostfwd target, see the Makefile's 9p-up target).
package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
)

const (
	tversion = 100
	rversion = 101
	tattach  = 104
	rattach  = 105
	rerror   = 107
	twalk    = 110
	rwalk    = 111
	topen    = 112
	ropen    = 113
	tcreate  = 114
	rcreate  = 115
	tread    = 116
	rread    = 117
	twrite   = 118
	rwrite   = 119
	tclunk   = 120
	rclunk   = 121
	tremove  = 122
	rremove  = 123
	tstat    = 124
	rstat    = 125

	noFID = 0xffffffff

	oread  = 0
	owrite = 1
	ordwr  = 2
	otrunc = 0x10

	dmdir = 0x80000000
)

type client struct {
	c     net.Conn
	tag   uint16
	msize uint32
}

func main() {
	if len(os.Args) < 4 {
		usage()
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	long := false
	if cmd == "ls" && len(args) > 0 && args[0] == "-l" {
		long = true
		args = args[1:]
	}
	if len(args) < 2 {
		usage()
	}
	addr, path := args[0], args[1]

	cl, err := dial(addr)
	if err != nil {
		fatal(err)
	}
	defer cl.c.Close()
	if err := cl.version(); err != nil {
		fatal(err)
	}
	uname := os.Getenv("N9P_USER")
	if uname == "" {
		uname = os.Getenv("USER")
	}
	if uname == "" {
		uname = "none"
	}
	if err := cl.attach(0, uname, ""); err != nil {
		fatal(err)
	}
	defer cl.clunkFid(0)

	switch cmd {
	case "ls":
		err = cl.ls(path, long)
	case "cat":
		err = cl.cat(path)
	case "write":
		err = cl.put(path, os.Stdin)
	case "mkdir":
		err = cl.mkdir(path)
	case "rm":
		err = cl.remove(path)
	case "stat":
		err = cl.statPath(path)
	default:
		usage()
	}
	if err != nil {
		fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: n9p <cmd> tcp!HOST!PORT PATH
  ls [-l]   list a directory
  cat       print a file
  write     read stdin, write to PATH (create/truncate)
  mkdir     create a directory
  rm        remove a file or empty directory
  stat      show one entry's stat`)
	os.Exit(2)
}

func fatal(err error) { fmt.Fprintln(os.Stderr, "n9p:", err); os.Exit(1) }

func dial(addr string) (*client, error) {
	host := addr
	if strings.HasPrefix(addr, "tcp!") {
		p := strings.SplitN(addr, "!", 3)
		if len(p) != 3 {
			return nil, fmt.Errorf("bad address %q (want tcp!host!port)", addr)
		}
		host = p[1] + ":" + p[2]
	}
	c, err := net.Dial("tcp", host)
	if err != nil {
		return nil, err
	}
	return &client{c: c, msize: 8192}, nil
}

// rpc sends one T-message (type + body) and returns the R-message body.
func (cl *client) rpc(typ byte, body []byte) (byte, []byte, error) {
	cl.tag++
	total := 4 + 1 + 2 + len(body)
	buf := make([]byte, 0, total)
	buf = appendU32(buf, uint32(total))
	buf = append(buf, typ)
	buf = appendU16(buf, cl.tag)
	buf = append(buf, body...)
	if _, err := cl.c.Write(buf); err != nil {
		return 0, nil, err
	}
	var sz [4]byte
	if _, err := io.ReadFull(cl.c, sz[:]); err != nil {
		return 0, nil, err
	}
	n := binary.LittleEndian.Uint32(sz[:])
	if n < 7 || n > cl.msize {
		return 0, nil, fmt.Errorf("bad message size %d", n)
	}
	msg := make([]byte, n-4)
	if _, err := io.ReadFull(cl.c, msg); err != nil {
		return 0, nil, err
	}
	rt, rb := msg[0], msg[3:]
	if rt == rerror {
		return rt, rb, fmt.Errorf("%s", string(rb[2:]))
	}
	return rt, rb, nil
}

func (cl *client) version() error {
	var b []byte
	b = appendU32(b, cl.msize)
	b = appendStr(b, "9P2000")
	_, rb, err := cl.rpc(tversion, b)
	if err != nil {
		return err
	}
	cl.msize = le32(rb)
	ver := stringRb(rb[4:])
	if ver != "9P2000" {
		return fmt.Errorf("server wants version %q, not 9P2000", ver)
	}
	return nil
}

func (cl *client) attach(fid uint32, uname, aname string) error {
	var b []byte
	b = appendU32(b, fid)
	b = appendU32(b, noFID)
	b = appendStr(b, uname)
	b = appendStr(b, aname)
	_, _, err := cl.rpc(tattach, b)
	return err
}

func (cl *client) walk(fid, newfid uint32, names []string) error {
	var b []byte
	b = appendU32(b, fid)
	b = appendU32(b, newfid)
	b = appendU16(b, uint16(len(names)))
	for _, n := range names {
		b = appendStr(b, n)
	}
	_, rb, err := cl.rpc(twalk, b)
	if err != nil {
		return err
	}
	n := le16(rb)
	if int(n) != len(names) {
		return fmt.Errorf("walk %v: reached only %d of %d elements", names, n, len(names))
	}
	return nil
}

func (cl *client) open(fid uint32, mode uint8) error {
	var b []byte
	b = appendU32(b, fid)
	b = append(b, mode)
	_, _, err := cl.rpc(topen, b)
	return err
}

func (cl *client) create(fid uint32, name string, perm uint32, mode uint8) error {
	var b []byte
	b = appendU32(b, fid)
	b = appendStr(b, name)
	b = appendU32(b, perm)
	b = append(b, mode)
	_, _, err := cl.rpc(tcreate, b)
	return err
}

func (cl *client) read(fid uint32, off uint64, count uint32) ([]byte, error) {
	var b []byte
	b = appendU32(b, fid)
	b = appendU64(b, off)
	b = appendU32(b, count)
	_, rb, err := cl.rpc(tread, b)
	if err != nil {
		return nil, err
	}
	n := le32(rb)
	if int(4+n) > len(rb) {
		return nil, fmt.Errorf("short Rread")
	}
	return rb[4 : 4+n], nil
}

func (cl *client) readAll(fid uint32) ([]byte, error) {
	var out []byte
	var off uint64
	for {
		d, err := cl.read(fid, off, cl.msize-24)
		if err != nil {
			return out, err
		}
		if len(d) == 0 {
			return out, nil
		}
		out = append(out, d...)
		off += uint64(len(d))
	}
}

func (cl *client) write(fid uint32, off uint64, data []byte) (uint32, error) {
	var b []byte
	b = appendU32(b, fid)
	b = appendU64(b, off)
	b = appendU32(b, uint32(len(data)))
	b = append(b, data...)
	_, rb, err := cl.rpc(twrite, b)
	if err != nil {
		return 0, err
	}
	return le32(rb), nil
}

func (cl *client) clunkFid(fid uint32) error {
	var b []byte
	b = appendU32(b, fid)
	_, _, err := cl.rpc(tclunk, b)
	return err
}

func (cl *client) rpcRemove(fid uint32) error {
	var b []byte
	b = appendU32(b, fid)
	_, _, err := cl.rpc(tremove, b)
	return err
}

func (cl *client) statPath(path string) error {
	fid := uint32(1)
	if err := cl.walkPath(0, fid, path); err != nil {
		return err
	}
	defer cl.clunkFid(fid)
	var b []byte
	b = appendU32(b, fid)
	_, rb, err := cl.rpc(tstat, b)
	if err != nil {
		return err
	}
	// Rstat body = count[2] stat.size[2] <stat fields>; the size field
	// counts the fields (and strings) that follow it, not itself.
	stat := rb[2:]
	if len(stat) < 2 {
		return fmt.Errorf("short Rstat")
	}
	sz := int(le16(stat))
	st, err := parseStat(stat[2 : 2+sz])
	if err != nil {
		return err
	}
	fmt.Println(st.long())
	return nil
}

func (cl *client) ls(path string, long bool) error {
	fid := uint32(1)
	if err := cl.walkPath(0, fid, path); err != nil {
		return err
	}
	defer cl.clunkFid(fid)
	if err := cl.open(fid, oread); err != nil {
		return err
	}
	data, err := cl.readAll(fid)
	if err != nil {
		return err
	}
	for len(data) >= 2 {
		n := int(le16(data))
		if n < 2 || 2+n > len(data) {
			break
		}
		st, err := parseStat(data[2 : 2+n])
		if err != nil {
			return err
		}
		if long {
			fmt.Println(st.long())
		} else {
			fmt.Println(st.name)
		}
		data = data[2+n:]
	}
	return nil
}

func (cl *client) cat(path string) error {
	fid := uint32(1)
	if err := cl.walkPath(0, fid, path); err != nil {
		return err
	}
	defer cl.clunkFid(fid)
	if err := cl.open(fid, oread); err != nil {
		return err
	}
	data, err := cl.readAll(fid)
	if err != nil {
		return err
	}
	os.Stdout.Write(data)
	return nil
}

func (cl *client) put(path string, r io.Reader) error {
	dir, base := splitPath(path)
	fid := uint32(1)
	if err := cl.walkPath(0, fid, dir); err != nil {
		return err
	}
	// If the file exists, truncate and write; otherwise create it.  A
	// successful Tcreate leaves the new file open on the same fid.
	if err := cl.walk(fid, fid, []string{base}); err == nil {
		if err := cl.open(fid, owrite|otrunc); err != nil {
			return err
		}
	} else if err := cl.create(fid, base, 0666, owrite); err != nil {
		return err
	}
	return cl.writeAll(fid, r)
}

func (cl *client) writeAll(fid uint32, r io.Reader) error {
	defer cl.clunkFid(fid)
	buf := make([]byte, cl.msize-24)
	var off uint64
	for {
		n, err := r.Read(buf)
		if n > 0 {
			wn, werr := cl.write(fid, off, buf[:n])
			if werr != nil {
				return werr
			}
			off += uint64(wn)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (cl *client) mkdir(path string) error {
	dir, base := splitPath(path)
	dfid := uint32(1)
	if err := cl.walkPath(0, dfid, dir); err != nil {
		return err
	}
	if err := cl.create(dfid, base, 0777|dmdir, oread); err != nil {
		return err
	}
	return cl.clunkFid(dfid)
}

func (cl *client) remove(path string) error {
	fid := uint32(1)
	if err := cl.walkPath(0, fid, path); err != nil {
		return err
	}
	return cl.rpcRemove(fid)
}

func (cl *client) walkPath(root, newfid uint32, path string) error {
	elems := pathElems(path)
	if len(elems) == 0 {
		if root == newfid {
			return nil
		}
		return cl.walk(root, newfid, nil)
	}
	return cl.walk(root, newfid, elems)
}

// ---- stat parsing ----

type statEntry struct {
	typ    uint16
	dev    uint32
	qtype  uint8
	qvers  uint32
	qpath  uint64
	mode   uint32
	atime  uint32
	mtime  uint32
	length uint64
	name   string
	uid    string
	gid    string
	muid   string
}

func parseStat(b []byte) (statEntry, error) {
	var s statEntry
	if len(b) < 39 {
		return s, fmt.Errorf("short stat (%d bytes)", len(b))
	}
	s.typ = le16(b[0:])
	s.dev = le32(b[2:])
	s.qtype = b[6]
	s.qvers = le32(b[7:])
	s.qpath = le64(b[11:])
	s.mode = le32(b[19:])
	s.atime = le32(b[23:])
	s.mtime = le32(b[27:])
	s.length = le64(b[31:])
	o := 39
	var err error
	if s.name, o, err = strAt(b, o); err != nil {
		return s, err
	}
	if s.uid, o, err = strAt(b, o); err != nil {
		return s, err
	}
	if s.gid, o, err = strAt(b, o); err != nil {
		return s, err
	}
	if s.muid, o, err = strAt(b, o); err != nil {
		return s, err
	}
	return s, nil
}

func (s statEntry) long() string {
	t := "-"
	if s.mode&dmdir != 0 {
		t = "d"
	}
	return fmt.Sprintf("%s%s %8d %-10s %-10s %s", t, perm(s.mode), s.length, s.uid, s.gid, s.name)
}

func perm(mode uint32) string {
	m := mode & 0777
	var b []byte
	for _, sh := range []uint{6, 3, 0} {
		bits := (m >> sh) & 7
		for i, c := range []byte{'r', 'w', 'x'} {
			if bits&(1<<(2-uint(i))) != 0 {
				b = append(b, c)
			} else {
				b = append(b, '-')
			}
		}
	}
	return string(b)
}

// ---- encoding helpers ----

func appendU16(b []byte, v uint16) []byte {
	var t [2]byte
	binary.LittleEndian.PutUint16(t[:], v)
	return append(b, t[:]...)
}
func appendU32(b []byte, v uint32) []byte {
	var t [4]byte
	binary.LittleEndian.PutUint32(t[:], v)
	return append(b, t[:]...)
}
func appendU64(b []byte, v uint64) []byte {
	var t [8]byte
	binary.LittleEndian.PutUint64(t[:], v)
	return append(b, t[:]...)
}
func appendStr(b []byte, s string) []byte {
	b = appendU16(b, uint16(len(s)))
	return append(b, s...)
}
func le16(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }
func le32(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }
func le64(b []byte) uint64 { return binary.LittleEndian.Uint64(b) }

func stringRb(b []byte) string {
	n := int(le16(b))
	return string(b[2 : 2+n])
}
func strAt(b []byte, o int) (string, int, error) {
	if o+2 > len(b) {
		return "", 0, fmt.Errorf("short string")
	}
	n := int(le16(b[o:]))
	o += 2
	if o+n > len(b) {
		return "", 0, fmt.Errorf("short string body")
	}
	return string(b[o : o+n]), o + n, nil
}

func pathElems(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

func splitPath(p string) (dir, base string) {
	p = strings.TrimRight(p, "/")
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}
