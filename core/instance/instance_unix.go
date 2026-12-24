//go:build darwin || (linux && !android)

package instance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"projectb/timeline"
)

// Owner holds a profile folder: an exclusive flock on the folder's lock file, kept for the
// process's life, and a unix socket that later copies hand their requests to.
type Owner struct {
	lock   *os.File
	socket string
	ln     *net.UnixListener
}

// Claim takes the profile folder dir. It returns the Owner when this copy now owns it. When
// another copy owns it, Claim hands that copy s and returns nil: this copy then quits.
func Claim(dir string, s Start) (*Owner, error) { return claim(dir, s, 0) }

// ClaimAfter takes the folder dir once the copy that owns it has gone, waiting up to wait for
// it: a copy the Flatpak portal starts for an update (Spawn) starts at once, while the copy it
// replaces is still quitting, and mustn't hand itself over to that one. Past wait, the owner
// still running, it hands over as Claim does.
func ClaimAfter(dir string, wait time.Duration) (*Owner, error) { return claim(dir, Start{}, wait) }

func claim(dir string, s Start, wait time.Duration) (*Owner, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	socket, err := socketPath(dir)
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(wait); ; time.Sleep(50 * time.Millisecond) {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			lock.Close()
			return nil, err
		}
		if !time.Now().Before(deadline) {
			lock.Close()
			return nil, handOver(socket, s)
		}
	}
	// A socket file left here is a crashed owner's: we hold the lock, so nobody listens on it.
	os.Remove(socket)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &Owner{lock: lock, socket: socket, ln: ln}, nil
}

// socketPath is where the owner of dir listens. A unix socket's path is limited to 104
// bytes on macOS and 108 on Linux, which a profile folder's own path can pass, so the socket
// lives in a folder of the system's (socketDir), named by a hash of the folder's real path.
func socketPath(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(real))
	return filepath.Join(socketDir(), "project-b-"+hex.EncodeToString(sum[:8])+".sock"), nil
}

// handOver sends urls to the owner listening at socket.
func handOver(socket string, s Start) error {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	return json.NewEncoder(conn).Encode(request{Start: s})
}

// Quit asks the copy that owns dir to quit, and returns its process, or 0 when no copy
// owns dir: its lock is free.
func Quit(dir string) (int, error) {
	r, err := ask(dir, request{Quit: true}, 0)
	return r.PID, err
}

// LossOf asks the copy that owns dir what quitting it would lose, waiting up to wait; nothing
// when no copy owns dir.
func LossOf(dir string, wait time.Duration) (Loss, error) {
	r, err := ask(dir, request{Loss: true}, wait)
	return r.Loss, err
}

// ask sends the copy that owns dir r and returns its answer, or none when no copy owns it.
// It waits up to wait, or as long as it takes for 0.
func ask(dir string, r request, wait time.Duration) (reply, error) {
	var got reply
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		return got, nil
	}
	if err != nil {
		return got, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err == nil {
		return got, nil
	} else if !errors.Is(err, syscall.EWOULDBLOCK) {
		return got, err
	}
	socket, err := socketPath(dir)
	if err != nil {
		return got, err
	}
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return got, err
	}
	defer conn.Close()
	if wait > 0 {
		conn.SetDeadline(time.Now().Add(wait))
	}
	if err := json.NewEncoder(conn).Encode(r); err != nil {
		return got, err
	}
	return got, json.NewDecoder(conn).Decode(&got)
}

// Serve hands each request from another copy to handover, or to quit when it asks this
// copy to quit, once this copy has answered with its process, or answers it with loss. All
// run on one goroutine of its own, until Close, but loss, which waits for pages: each call
// has its own.
func (o *Owner) Serve(handover func(Start), quit func(), loss func() Loss) {
	go func() {
		for {
			conn, err := o.ln.Accept()
			if err != nil {
				return
			}
			var r request
			err = json.NewDecoder(conn).Decode(&r)
			if err == nil && r.Loss {
				go func() {
					defer conn.Close()
					if err := json.NewEncoder(conn).Encode(reply{Loss: loss()}); err != nil {
						timeline.Errorf("instance: answering another copy: %v", err)
					}
				}()
				continue
			}
			if err == nil && r.Quit {
				err = json.NewEncoder(conn).Encode(reply{PID: os.Getpid()})
			}
			conn.Close()
			if err != nil {
				timeline.Errorf("instance: a request from another copy: %v", err)
				continue
			}
			if r.Quit {
				quit()
				continue
			}
			handover(r.Start)
		}
	}()
}

// Close stops listening, which removes the socket, and gives the folder up.
func (o *Owner) Close() {
	o.ln.Close()
	o.lock.Close()
}
