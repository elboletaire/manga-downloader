// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

/*
#cgo LDFLAGS: -llog
#include <stdlib.h>
#include <android/log.h>

static void logcatLine(const char *line) {
	__android_log_write(ANDROID_LOG_INFO, "GoLog", line);
}
*/
import "C"

import (
	"bufio"
	"io"
	"log"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// Android discards a process's stdout and stderr, so log.Printf never reaches
// logcat. log writes to logcat synchronously, because log.Fatal exits before a
// reader goroutine could run. The fds catch runtime panics and native output.
func init() {
	log.SetOutput(logcatWriter{})
	for _, fd := range []int{1, 2} {
		r, w, err := os.Pipe()
		if err != nil {
			return
		}
		if err := syscall.Dup3(int(w.Fd()), fd, 0); err != nil {
			r.Close()
			w.Close()
			return
		}
		w.Close()
		go copyToLogcat(r)
	}
}

// logcatWriter sends each write to logcat as one line.
type logcatWriter struct{}

func (logcatWriter) Write(p []byte) (int, error) {
	cs := C.CString(strings.TrimRight(string(p), "\n"))
	defer C.free(unsafe.Pointer(cs))
	C.logcatLine(cs)

	return len(p), nil
}

// copyToLogcat sends each line of r to logcat until the pipe closes. It reads
// with no line limit, so a long line can't stop the reader and block the writer.
func copyToLogcat(r io.Reader) {
	rd := bufio.NewReader(r)
	for {
		line, err := rd.ReadString('\n')
		if len(line) > 0 {
			cs := C.CString(line)
			C.logcatLine(cs)
			C.free(unsafe.Pointer(cs))
		}
		if err != nil {
			return
		}
	}
}
