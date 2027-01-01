package containerd

import (
	"os"
	"os/exec"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func TestProcReapAcquire(t *testing.T) {
	const helperEnv = "RUNJ_TEST_PROC_REAP_ACQUIRE"

	if os.Getenv(helperEnv) == "1" {
		if err := procReapAcquire(); err != nil {
			t.Fatalf("procReapAcquire() failed: %v", err)
		}

		// FreeBSD <sys/procctl.h>, struct procctl_reaper_status.
		const (
			procReapStatus    = 4
			reaperStatusOwned = 0x1
		)
		var status struct {
			flags                 uint32
			children, descendants uint32
			reaper, pid           int32
			_                     [15]uint32
		}
		_, _, errno := unix.Syscall6(unix.SYS_PROCCTL, _P_PID, uintptr(os.Getpid()), procReapStatus, uintptr(unsafe.Pointer(&status)), 0, 0)
		if errno != 0 {
			t.Fatalf("procctl(PROC_REAP_STATUS): %v", errno)
		}
		if status.flags&reaperStatusOwned == 0 {
			t.Fatalf("PROC_REAP_STATUS flags = %#x, want REAPER_STATUS_OWNED set", status.flags)
		}
		return
	}

	// Run this test again in a separate process.
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(executable, "-test.run=^TestProcReapAcquire$")
	cmd.Env = append(os.Environ(), helperEnv+"=1")

	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("subprocess failed: %v\n%s", err, output)
	}
}
