package containerd

import "golang.org/x/sys/unix"

// Consider contributing the following to upstream containerd

// SetReaper sets this process as the reaper for its orphaned descendant processes
func SetReaper() error {
	return procReapAcquire()
}

const (
	//nolint:golint // match symbol name
	_P_PID = 0 // https://github.com/freebsd/freebsd-src/blob/098dbd7ff7f3da9dda03802cdb2d8755f816eada/sys/sys/wait.h#L109
	//nolint:golint // match symbol name
	_PROC_REAP_ACQUIRE = 2 // https://github.com/freebsd/freebsd-src/blob/098dbd7ff7f3da9dda03802cdb2d8755f816eada/sys/sys/procctl.h#L49
)

func procReapAcquire() error {
	pid := unix.Getpid()
	_, _, err := unix.Syscall6(unix.SYS_PROCCTL, _P_PID, uintptr(pid), _PROC_REAP_ACQUIRE, 0, 0, 0)
	if err != 0 {
		return err
	}
	return nil
}

// End section for upstream contribution
