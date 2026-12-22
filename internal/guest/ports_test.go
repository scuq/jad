package guest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListening(t *testing.T) {
	proc := t.TempDir()
	_ = os.MkdirAll(filepath.Join(proc, "net"), 0o755)
	// 127.0.0.1:18080 and 0.0.0.0:3128 listen, 127.0.0.1:22 is connected.
	tcp := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:46A0 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 111 1
   1: 00000000:0C38 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 222 1
   2: 0100007F:0016 0100007F:9C40 01 00000000:00000000 00:00000000 00000000  1000        0 333 1
`
	// [::]:18080 listens: the same port as on IPv4.
	tcp6 := `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000000000000:46A0 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 444 1
`
	_ = os.WriteFile(filepath.Join(proc, "net", "tcp"), []byte(tcp), 0o644)
	_ = os.WriteFile(filepath.Join(proc, "net", "tcp6"), []byte(tcp6), 0o644)
	for pid, ino := range map[string]string{"7": "111", "1": "222"} {
		_ = os.MkdirAll(filepath.Join(proc, pid, "fd"), 0o755)
		_ = os.Symlink("socket:["+ino+"]", filepath.Join(proc, pid, "fd", "3"))
	}
	_ = os.WriteFile(filepath.Join(proc, "7", "comm"), []byte("node\n"), 0o644)
	got := listening(proc, 1)
	if len(got) != 1 || got[0].Port != 18080 || got[0].Process != "node" || got[0].Addr != "127.0.0.1,::" {
		t.Fatalf("listening = %+v", got)
	}
}
