package main

import (
	"context"

	"github.com/containerd/containerd/v2/pkg/shim"
	"go.sbk.wtf/runj/containerd"
)

func main() {
	shim.RunShim(context.Background(), containerd.NewManager("wtf.sbk.runj.v1"))
}
