package slicetest

import "path/filepath"

// pageSharedArgs (CP 9.9) returns the include flags and sources that a
// shared t_pool or t_vec instance needs on host lane laneName (x86_64 or
// i386): core/t_page_shared, core/t_spinlock and core/t_atomic with the
// lane's generated assembly. withMock adds core/t_spinlock/t_arch_mock.c as
// its own translation unit, for host harnesses that do not include it (the
// HAL hooks have no bodies until CP 12.16).
func pageSharedArgs(laneName string, withMock bool) (incs, srcs []string) {
	shared := filepath.Join(f64Repo, "core", "t_page_shared")
	spin := filepath.Join(f64Repo, "core", "t_spinlock")
	atomic := filepath.Join(f64Repo, "core", "t_atomic")
	incs = []string{"-I" + shared, "-I" + spin, "-I" + atomic}
	srcs = []string{
		filepath.Join(shared, "t_page_shared.c"),
		filepath.Join(spin, "t_spinlock.c"),
		filepath.Join(atomic, "t_atomic.c"),
		filepath.Join(atomic, "t_atomic."+laneName+".S"),
	}
	if withMock {
		srcs = append(srcs, filepath.Join(spin, "t_arch_mock.c"))
	}
	return incs, srcs
}
