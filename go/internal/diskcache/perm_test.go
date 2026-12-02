package diskcache

import "runtime"

// runtimeIsUnix reports whether file permission bits are meaningful on this system.
func runtimeIsUnix() bool { return runtime.GOOS != "windows" }
