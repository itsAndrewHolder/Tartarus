package gates

import (
	"fmt"
	"io"
	"path"
	"strings"
)

// CP 7.13d: the initramfs of the real-kernel lanes (gate L3-kernel) is a
// cpio archive in the "new ASCII" (newc) form, the one the Linux kernel
// unpacks into its root file system at boot. The image has no cpio tool, so
// the gate writes the archive itself. The archive is the same for the same
// entries: no times, owner 0, inode numbers in entry order.

// cpio entry kinds, as the file-type bits of a Unix mode.
const (
	cpioDir  = 0o040000
	cpioFile = 0o100000
	cpioChar = 0o020000
)

// cpioEntry is one member of the archive. Name is the path inside the
// archive, relative and slash-separated (no leading "/", no "." or ".."
// part). Mode holds the file-type bits (cpioDir, cpioFile or cpioChar) and
// the permission bits. Data is a regular file's content; Major and Minor
// are a character device's numbers.
type cpioEntry struct {
	Name  string
	Mode  uint32
	Data  []byte
	Major uint32
	Minor uint32
}

// cpioTrailer is the name of the member that ends a newc archive.
const cpioTrailer = "TRAILER!!!"

// writeCpioNewc writes entries as a newc archive. The kernel creates each
// member in archive order and never creates a missing parent, so a member
// whose directory was not written before it is refused here, as are an
// unclean or repeated name and an entry kind other than the three above.
func writeCpioNewc(w io.Writer, entries []cpioEntry) error {
	dirs := map[string]bool{".": true}
	seen := map[string]bool{}
	for i, e := range entries {
		if err := checkCpioName(e.Name); err != nil {
			return err
		}
		if seen[e.Name] {
			return fmt.Errorf("cpio: %q is listed twice", e.Name)
		}
		seen[e.Name] = true
		if parent := path.Dir(e.Name); !dirs[parent] {
			return fmt.Errorf("cpio: %q comes before its directory %q", e.Name, parent)
		}
		nlink := uint32(1)
		var data []byte
		switch e.Mode &^ 0o7777 {
		case cpioDir:
			dirs[e.Name] = true
			nlink = 2
		case cpioFile:
			data = e.Data
		case cpioChar:
		default:
			return fmt.Errorf("cpio: %q has unsupported mode %o", e.Name, e.Mode)
		}
		if (e.Mode&^0o7777 != cpioFile && len(e.Data) != 0) || (e.Mode&^0o7777 != cpioChar && (e.Major != 0 || e.Minor != 0)) {
			return fmt.Errorf("cpio: %q carries fields its kind does not have", e.Name)
		}
		if err := writeCpioMember(w, uint32(i+1), e.Mode, nlink, e.Major, e.Minor, e.Name, data); err != nil {
			return err
		}
	}
	if err := writeCpioMember(w, 0, 0, 1, 0, 0, cpioTrailer, nil); err != nil {
		return err
	}
	return nil
}

// checkCpioName accepts a clean relative slash path.
func checkCpioName(name string) error {
	if name == "" || name == cpioTrailer || strings.HasPrefix(name, "/") || path.Clean(name) != name ||
		name == "." || name == ".." || strings.HasPrefix(name, "../") || strings.ContainsRune(name, 0) {
		return fmt.Errorf("cpio: %q is not a clean relative path", name)
	}
	return nil
}

// writeCpioMember writes one newc member: the 110-byte header of the magic
// "070701" and thirteen 8-digit hexadecimal fields, the name with its NUL,
// padding to a multiple of 4 bytes, the data and its padding.
func writeCpioMember(w io.Writer, ino, mode, nlink, major, minor uint32, name string, data []byte) error {
	if uint64(len(data)) > 0xffffffff {
		return fmt.Errorf("cpio: %q is too large for the newc form", name)
	}
	fields := [13]uint32{
		ino, mode, 0, 0, nlink, 0, // inode, mode, owner, group, links, modification time
		uint32(len(data)),
		0, 0, // device of the file system
		major, minor, // device numbers of a device node
		uint32(len(name) + 1),
		0, // check (unused in the 070701 form)
	}
	var b strings.Builder
	b.WriteString("070701")
	for _, f := range fields {
		fmt.Fprintf(&b, "%08x", f)
	}
	b.WriteString(name)
	b.WriteByte(0)
	b.WriteString(strings.Repeat("\x00", pad4(b.Len())))
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	_, err := io.WriteString(w, strings.Repeat("\x00", pad4(len(data))))
	return err
}

// pad4 is the number of bytes that bring n to a multiple of 4.
func pad4(n int) int {
	return (4 - n%4) % 4
}
