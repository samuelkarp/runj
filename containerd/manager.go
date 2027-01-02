package containerd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	bootapi "github.com/containerd/containerd/api/runtime/bootstrap/v1"
	"github.com/containerd/containerd/api/types"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/shim"
	"github.com/containerd/log"
	"golang.org/x/sys/unix"
)

// NewManager returns the runj shim.  The manager forks the
// shim process and handles fallback cleanup; the task API is served by the
// plugin-registered service (see NewTaskService).
func NewManager(name string) shim.Shim {
	return manager{name: name}
}

type manager struct {
	name string
}

func (m manager) Name() string {
	return m.name
}

// Start returns the bootstrap result that tells containerd how to connect
// to the shim. Each runtime decides whether to start a shim per container
// or share one across a group of containers or an entire machine.
//
// The current process exits when Start returns. If no existing shim can
// serve the container, Start must fork a new one before returning its
// socket address. runj forks a separate shim for each container.
func (m manager) Start(ctx context.Context, opts *bootapi.BootstrapParams) (_ *bootapi.BootstrapResult, retErr error) {
	id := opts.InstanceID
	cmd, err := newReexec(ctx, id, opts.ContainerdGrpcAddress)
	if err != nil {
		return nil, err
	}
	address, err := shim.SocketAddress(ctx, opts.ContainerdGrpcAddress, id, false)
	if err != nil {
		return nil, err
	}
	socket, err := shim.NewSocket(address)
	if err != nil {
		if !shim.SocketEaddrinuse(err) {
			return nil, err
		}
		if err := shim.RemoveSocket(address); err != nil {
			return nil, fmt.Errorf("remove already used socket: %w", err)
		}
		if socket, err = shim.NewSocket(address); err != nil {
			return nil, err
		}
	}
	f, err := socket.File()
	if err != nil {
		return nil, err
	}
	cmd.ExtraFiles = append(cmd.ExtraFiles, f)

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		if retErr != nil {
			_ = shim.RemoveSocket(address)
			cmd.Process.Kill()
		}
	}()
	// make sure to wait after start
	go cmd.Wait()
	if err := shim.WritePidFile("shim.pid", cmd.Process.Pid); err != nil {
		return nil, err
	}

	return &bootapi.BootstrapResult{
		Version:  3,
		Protocol: "ttrpc",
		Address:  address,
	}, nil
}

// Stop is the fallback cleanup invoked via the `delete` binary call when
// containerd cannot reconnect to the shim.  It removes the jail and returns a
// synthetic exit status.  Stop should call runj delete but importantly _not_
// remove the shim's socket as that should happen when the shim is shut down.
func (m manager) Stop(ctx context.Context, id string) (shim.StopStatus, error) {
	if err := execKill(ctx, id, "KILL", true, 0); err != nil {
		log.G(ctx).WithError(err).Warn("failed to runj kill")
	}
	if err := execDelete(ctx, id); err != nil {
		log.G(ctx).WithError(err).Warn("failed to runj delete")
	}
	return shim.StopStatus{
		ExitedAt:   time.Now(),
		ExitStatus: 128 + int(unix.SIGKILL),
	}, nil
}

// Info returns runtime information for the shim.
func (m manager) Info(ctx context.Context, optionsR io.Reader) (*types.RuntimeInfo, error) {
	return &types.RuntimeInfo{Name: m.name}, nil
}

// newReexec creates a new exec.Cmd for running the shim API
func newReexec(ctx context.Context, id, containerdAddress string) (*exec.Cmd, error) {
	ns, err := namespaces.NamespaceRequired(ctx)
	if err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	args := []string{
		"-namespace", ns,
		"-id", id,
		"-address", containerdAddress,
	}
	cmd := exec.Command(self, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "GOMAXPROCS=2")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		// Ensure a new process group is used so signals are not propagated by a calling shell
		Setpgid: true,
		Pgid:    0,
	}
	return cmd, nil
}
