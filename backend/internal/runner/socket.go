package runner

import (
	"encoding/binary"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

func ipcNamespace() uint64 {
	var ns unix.Stat_t
	if unix.Stat("/proc/self/ns/ipc", &ns) != nil {
		return 0
	}
	return ns.Ino
}

func sendListener(conn *net.UnixConn, listener *net.TCPListener) error {
	file, err := listener.File()
	if err != nil {
		return err
	}
	defer file.Close()
	_, _, err = conn.WriteMsgUnix([]byte{1}, unix.UnixRights(int(file.Fd())), nil)
	if err != nil {
		return err
	}
	return binary.Write(conn, binary.LittleEndian, ipcNamespace())
}

func receiveListener(conn *net.UnixConn) (net.Listener, bool) {
	var tag [1]byte
	control := make([]byte, unix.CmsgSpace(4))
	_, n, flags, _, err := conn.ReadMsgUnix(tag[:], control)
	if err != nil {
		return nil, false
	}
	if tag[0] == 0 {
		return nil, true
	}
	messages, err := unix.ParseSocketControlMessage(control[:n])
	if err != nil || len(messages) != 1 || flags&unix.MSG_CTRUNC != 0 {
		return nil, false
	}
	fds, err := unix.ParseUnixRights(&messages[0])
	if err != nil || len(fds) != 1 {
		return nil, false
	}
	file := os.NewFile(uintptr(fds[0]), "job proxy")
	defer file.Close()
	listener, err := net.FileListener(file)
	return listener, err == nil
}
