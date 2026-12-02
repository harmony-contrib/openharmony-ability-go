//go:build openharmony || linux

package viva

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/vivaui/viva/host/filewatch"
)

const ohosInotifyMask = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MODIFY |
	syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_ATTRIB |
	syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF | syscall.IN_UNMOUNT | syscall.IN_ONLYDIR

func init() {
	platformFileWatchOpener = openInotifyFileWatch
}

type ohosInotifyWatch struct {
	fd   int
	file *os.File
	root string
	tree bool
	skip func(string) bool
	sink filewatch.Sink
	wds  map[int32]string
	done chan struct{}
	once sync.Once
}

func openInotifyFileWatch(dir string, tree bool, skip func(string) bool, sink filewatch.Sink) (func(), error) {
	dir = filepath.Clean(dir)
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, os.NewSyscallError("inotify_init1", err)
	}
	w := &ohosInotifyWatch{
		fd:   fd,
		root: dir,
		tree: tree,
		skip: skip,
		sink: sink,
		wds:  map[int32]string{},
		done: make(chan struct{}),
	}
	rootWD, err := syscall.InotifyAddWatch(fd, dir, ohosInotifyMask)
	if err != nil {
		_ = syscall.Close(fd)
		return nil, &os.PathError{Op: "inotify_add_watch", Path: dir, Err: err}
	}
	w.wds[int32(rootWD)] = ""
	if tree {
		if err := w.addTree("", false); err != nil {
			_ = syscall.Close(fd)
			return nil, err
		}
	}
	w.file = os.NewFile(uintptr(fd), "inotify")
	go w.run()
	return w.close, nil
}

func (w *ohosInotifyWatch) addTree(rel string, found bool) error {
	base := filepath.Join(w.root, filepath.FromSlash(rel))
	return filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == base {
				return err
			}
			return nil
		}
		sub, relErr := filepath.Rel(w.root, path)
		if relErr != nil {
			return nil
		}
		sub = filepath.ToSlash(sub)
		if sub == "." {
			sub = ""
		}
		if path != base && found && sub != "" {
			w.sink.Post(sub)
		}
		if !entry.IsDir() || (path == base && rel == "") {
			return nil
		}
		if sub != "" && fileWatchSkipped(w.skip, sub) {
			return filepath.SkipDir
		}
		if len(w.wds) >= filewatch.MaxDirectories {
			if found {
				w.sink.Resync()
				return filepath.SkipAll
			}
			return filewatch.ErrTooLarge
		}
		wd, err := syscall.InotifyAddWatch(w.fd, path, ohosInotifyMask)
		if err != nil {
			if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR) {
				return nil
			}
			if found {
				w.sink.Resync()
				return filepath.SkipAll
			}
			return &os.PathError{Op: "inotify_add_watch", Path: path, Err: err}
		}
		w.wds[int32(wd)] = sub
		return nil
	})
}

func (w *ohosInotifyWatch) close() {
	w.once.Do(func() { _ = w.file.Close() })
	<-w.done
}

func (w *ohosInotifyWatch) run() {
	defer close(w.done)
	buf := make([]byte, 16*(syscall.SizeofInotifyEvent+syscall.NAME_MAX+1))
	for {
		n, err := w.file.Read(buf)
		if err != nil {
			if !errors.Is(err, os.ErrClosed) {
				w.sink.Resync()
			}
			return
		}
		parseInotifyBuffer(buf[:n], w.tree, w.skip, w.wds, w.sink, func(rel string) {
			_ = w.addTree(rel, true)
		})
	}
}
