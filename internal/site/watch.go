package site

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"time"
)

// Watch checks path every interval and calls apply whenever its content
// changes: with the new site, or with the error if the file no longer loads
// (the caller decides whether to keep the last good site). A file that does
// not exist yields (nil, fs.ErrNotExist) once, when it disappears. The first
// check runs immediately. Watch returns when ctx is done.
//
// Polling rather than filesystem events keeps it dependency-free and working
// on network shares (Samba, NFS) and bind mounts, where events are unreliable.
// Each check looks at the file's size and modification time, and reads it
// only when either has moved or another file has taken its name, or when it
// was last read a minute ago: a share's times may not move when its files
// do.
func Watch(ctx context.Context, path string, interval time.Duration, apply func(*Site, error)) {
	watch(ctx, path, interval, time.Minute, apply)
}

// watch is Watch, reading the file at least every fullRead.
func watch(ctx context.Context, path string, interval, fullRead time.Duration, apply func(*Site, error)) {
	var last []byte
	var lastErr string
	first, missing := true, false
	var seen fs.FileInfo // the file as it was at the last read
	var read time.Time   // when it was last read
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		info, err := os.Stat(path)
		if err == nil && seen != nil && lastErr == "" && !missing && os.SameFile(info, seen) &&
			info.Size() == seen.Size() && info.ModTime().Equal(seen.ModTime()) && time.Since(read) < fullRead {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			continue
		}
		seen, read = info, time.Now() // stat before reading: a write between them is seen next time
		data, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if first || !missing {
				missing, last = true, nil
				apply(nil, fs.ErrNotExist)
			}
		case err != nil: // unreadable: report once per distinct error
			if err.Error() != lastErr {
				lastErr = err.Error()
				apply(nil, err)
			}
		case first || missing || lastErr != "" || !bytes.Equal(data, last):
			missing, last, lastErr = false, data, ""
			apply(Parse(path, data))
		}
		first = false
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
