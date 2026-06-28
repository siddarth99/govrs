// Package govrs is a Go interface to Meta's VRS file format
// (https://github.com/facebookresearch/vrs).
//
// It wraps the C++ vrs library through a small C-ABI bridge (see ./bridge),
// compiled into a single shared library that cgo links against. Because of the
// cgo dependency, building govrs requires a C++ toolchain and the VRS library;
// run `make libvrs && make bridge` once before `go build`/`go test`. See README.
package govrs

/*
#cgo CFLAGS: -I${SRCDIR}/bridge
#cgo LDFLAGS: -L${SRCDIR}/bridge/build -lgovrs_bridge -Wl,-rpath,${SRCDIR}/bridge/build
#include <stdlib.h>
#include "bridge.h"
*/
import "C"
