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
// changes, or one of the image files it names (in the images folder, which
// a file that doesn't load yet may also name): with the new site, or with
// the error if the file no longer loads (the caller decides whether to keep
// the last good site). A file that does not exist yields (nil,
// fs.ErrNotExist) once, when it disappears. The first check runs
// immediately. Watch returns when ctx is done.
//
// Polling rather than filesystem events keeps it dependency-free and working
// on network shares (Samba, NFS) and bind mounts, where events are unreliable.
func Watch(ctx context.Context, path string, interval time.Duration, apply func(*Site, error)) {
	var last []byte
	var lastErr string
	var images map[string]fileStamp // the image files it named
	first, missing := true, false
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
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
		case first || missing || lastErr != "" || !bytes.Equal(data, last) || changed(images):
			missing, last, lastErr = false, data, ""
			st, stamps, err := parse(path, data)
			images = stamps
			apply(st, err)
		}
		first = false
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
