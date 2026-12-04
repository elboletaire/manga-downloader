// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

/*
#cgo LDFLAGS: -llog
#include <stdlib.h>
#include <android/log.h>

static void logcatLine(const char *tag, const char *line) {
	__android_log_write(ANDROID_LOG_INFO, tag, line);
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
	"unicode/utf8"
	"unsafe"
)

// logcatChunk stays under the ~4 KB that __android_log_write keeps of a message.
const logcatChunk = 4000

// Android discards a process's stdout and stderr, so log.Printf never reaches
// logcat. log writes synchronously, since log.Fatal exits before a reader
// goroutine could run. The fds carry native output only (tag GoStdio): Go's
// panics already reach logcat under the tag Go.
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

// logcatWriter sends each write to logcat under GoLog, as one line.
type logcatWriter struct{}

func (logcatWriter) Write(p []byte) (int, error) {
	logcat("GoLog", strings.TrimRight(string(p), "\n"))

	return len(p), nil
}

// copyToLogcat sends each line of r to logcat under GoStdio until the pipe
// closes. It reads with no line limit, so a long line can't stop the reader
// and block the writer.
func copyToLogcat(r io.Reader) {
	rd := bufio.NewReader(r)
	for {
		line, err := rd.ReadString('\n')
		logcat("GoStdio", strings.TrimSuffix(line, "\n"))
		if err != nil {
			return
		}
	}
}

// logcat writes line under tag in chunks of at most logcatChunk bytes, each
// cut at a rune boundary so no character is split between two entries.
func logcat(tag, line string) {
	ctag := C.CString(tag)
	defer C.free(unsafe.Pointer(ctag))
	for len(line) > 0 {
		n := min(len(line), logcatChunk)
		for n < len(line) && !utf8.RuneStart(line[n]) {
			n--
		}
		if n == 0 { // no rune start in the chunk (binary output): cut it whole
			n = min(len(line), logcatChunk)
		}
		cs := C.CString(line[:n])
		C.logcatLine(ctag, cs)
		C.free(unsafe.Pointer(cs))
		line = line[n:]
	}
}
