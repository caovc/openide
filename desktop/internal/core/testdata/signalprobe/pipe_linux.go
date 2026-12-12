//go:build linux && cgo

// Package signalprobe runs a write from a foreign thread, like a Core worker.
// Go test files cannot import C, so only the Linux regression test imports this package.
package signalprobe

/*
#include <errno.h>
#include <pthread.h>
#include <stdint.h>
#include <unistd.h>

static void *write_byte(void *fd) {
    if (write((int)(intptr_t)fd, "x", 1) < 0) return (void *)(intptr_t)errno;
    return NULL;
}

static int worker_write(int fd) {
    pthread_t worker;
    void *result;
    int rc = pthread_create(&worker, NULL, write_byte, (void *)(intptr_t)fd);
    if (rc != 0) return -rc;
    rc = pthread_join(worker, &result);
    return rc != 0 ? -rc : (int)(intptr_t)result;
}
*/
import "C"

// Write returns the write errno, or a negative pthread error.
func Write(fd uintptr) int { return int(C.worker_write(C.int(fd))) }
