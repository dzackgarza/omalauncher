package main

import (
	"fmt"
	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const abi = "/usr/lib/systemd/libsystemd-shared-262.2-1.so"

var (
	nativeOnce     sync.Once
	parseCalendar  func(string, *uintptr, bool) int32
	nextCalendar   func(uintptr, uint64, *uint64) int32
	freeCalendar   func(uintptr) uintptr
	formatCalendar func(uintptr, **byte) int32
	parseSec       func(string, *uint64) int32
	rawBoolean     func(string) int32
	extract        func(**byte, **byte, uintptr, uint32) int32
	replaceEnv     func(**byte, **byte, ***byte, uintptr, uintptr) int32
	freeList       func(**byte) uintptr
	freeString     func(*byte)
	tzset          func()
	rawValidUnit   func(string, uint32) bool
	setTZEnv       func(string, string, int32) int32
	unsetTZEnv     func(string) int32
	getTZEnv       func(string) *byte
)

func initNative() {
	nativeOnce.Do(func() {
		h, err := purego.Dlopen(abi, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			panic(err)
		}
		for name, f := range map[string]interface{}{
			"calendar_spec_from_string_full": &parseCalendar, "calendar_spec_next_usec": &nextCalendar, "calendar_spec_free": &freeCalendar, "calendar_spec_to_string": &formatCalendar,
			"parse_sec": &parseSec, "parse_boolean": &rawBoolean, "extract_first_word": &extract, "replace_env_argv": &replaceEnv, "strv_free": &freeList, "free": &freeString, "tzset": &tzset, "setenv": &setTZEnv, "unsetenv": &unsetTZEnv, "getenv": &getTZEnv, "unit_name_is_valid": &rawValidUnit,
		} {
			addr, err := purego.Dlsym(h, name)
			if err != nil {
				panic(fmt.Errorf("%s %s: %w", abi, name, err))
			}
			purego.RegisterFunc(f, addr)
		}
		tzset()
	})
}
func boolean(s string) int32 {
	initNative()
	return rawBoolean(s)
}
func validUnit(name string, flags uint32) bool {
	initNative()
	return rawValidUnit(name, flags)
}
func calendar(input string, base int64) (string, int64, error) {
	initNative()
	var c uintptr
	if r := parseCalendar(input, &c, false); r < 0 {
		return "", 0, syscall.Errno(-r)
	}
	defer freeCalendar(c)
	var p *byte
	if r := formatCalendar(c, &p); r < 0 {
		return "", 0, syscall.Errno(-r)
	}
	defer freeString(p)
	norm := unix.BytePtrToString(p)
	if base < 0 {
		return norm, 0, nil
	}
	var next uint64
	r := nextCalendar(c, uint64(base), &next)
	if r == -int32(syscall.ENOENT) {
		return norm, -1, nil
	}
	if r < 0 {
		return norm, 0, syscall.Errno(-r)
	}
	return norm, int64(next), nil
}
func duration(s string) (time.Duration, error) {
	initNative()
	var us uint64
	if r := parseSec(s, &us); r < 0 {
		return 0, syscall.Errno(-r)
	}
	if us == ^uint64(0) {
		return time.Duration(1<<63 - 1), nil
	}
	if us > uint64((1<<63-1)/1000) {
		return 0, syscall.ERANGE
	}
	return time.Duration(us) * time.Microsecond, nil
}
func words(s string) ([]string, error) {
	initNative()
	buf, e := unix.ByteSliceFromString(s)
	if e != nil {
		return nil, e
	}
	defer runtime.KeepAlive(buf)
	p := &buf[0]
	var out []string
	const unquote = 1 << 5
	const cunescape = 1 << 1
	for {
		var a *byte
		r := extract(&p, &a, 0, unquote|cunescape)
		if r < 0 {
			return nil, syscall.Errno(-r)
		}
		if r == 0 {
			return out, nil
		}
		out = append(out, unix.BytePtrToString(a))
		freeString(a)
	}
}
func expand(args, env []string) ([]string, error) {
	initNative()
	a, e := syscall.SlicePtrFromStrings(args)
	if e != nil {
		return nil, e
	}
	b, e := syscall.SlicePtrFromStrings(env)
	if e != nil {
		return nil, e
	}
	var list **byte
	r := replaceEnv(&a[0], &b[0], &list, 0, 0)
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	if r < 0 {
		return nil, syscall.Errno(-r)
	}
	defer freeList(list)
	var out []string
	for p := list; p != nil && *p != nil; p = (**byte)(unsafe.Add(unsafe.Pointer(p), unsafe.Sizeof(*p))) {
		out = append(out, unix.BytePtrToString(*p))
	}
	if len(out) == 0 || strings.TrimSpace(out[0]) == "" {
		return nil, syscall.EINVAL
	}
	return out, nil
}

func refreshTimezone() {
	initNative()
	p := getTZEnv("TZ")
	original := ""
	if p != nil {
		original = unix.BytePtrToString(p)
	}
	alternate := "UTC0"
	if original == alternate {
		alternate = "GMT0"
	}
	if setTZEnv("TZ", alternate, 1) != 0 {
		return
	}
	tzset()
	if p == nil {
		unsetTZEnv("TZ")
	} else {
		setTZEnv("TZ", original, 1)
	}
	tzset()
}
