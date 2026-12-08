package monitor

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type LogOptions struct {
	Directory string
	Output    io.Writer // nil in interactive mode: never write over the dashboard.
	MaxBytes  int64
	Backups   int
}
type Logger struct {
	monitor    *Monitor
	writer     *rotatingWriter
	output     io.Writer
	stop, done chan struct{}
	once       sync.Once
	mu         sync.Mutex
	err        error
}

func NewLogger(m *Monitor, options LogOptions) (*Logger, error) {
	if m == nil {
		return nil, errors.New("log monitor is required")
	}
	if options.MaxBytes <= 0 {
		options.MaxBytes = 2 * 1024 * 1024
	}
	if options.Backups <= 0 {
		options.Backups = 3
	}
	if err := os.MkdirAll(options.Directory, 0700); err != nil {
		return nil, err
	}
	w := &rotatingWriter{path: filepath.Join(options.Directory, "agent.log"), limit: options.MaxBytes, backups: options.Backups}
	if err := w.open(); err != nil {
		return nil, err
	}
	l := &Logger{monitor: m, writer: w, output: options.Output, stop: make(chan struct{}), done: make(chan struct{})}
	go l.run()
	return l, nil
}
func (l *Logger) Write(data []byte) (int, error) {
	message := strings.TrimSpace(string(data))
	if message != "" {
		l.monitor.Detail("info", message)
	}
	return len(data), nil
}
func (l *Logger) record(e Entry) {
	data, err := json.Marshal(e)
	if err == nil {
		data = append(data, '\n')
		_, err = l.writer.Write(data)
		if l.output != nil {
			if _, outputErr := l.output.Write(data); err == nil {
				err = outputErr
			}
		}
	}
	if err != nil {
		l.mu.Lock()
		first := l.err == nil
		if first {
			l.err = err
		}
		l.mu.Unlock()
		l.monitor.DropLog()
		if first {
			l.monitor.Log("error", "Detailed log output failed; check log storage and permissions")
		}
	}
}
func (l *Logger) run() {
	defer close(l.done)
	for {
		select {
		case e := <-l.monitor.Events():
			l.record(e)
		case <-l.stop:
			for {
				select {
				case e := <-l.monitor.Events():
					l.record(e)
				default:
					return
				}
			}
		}
	}
}
func (l *Logger) Close() error {
	l.once.Do(func() {
		close(l.stop)
		<-l.done
		if err := l.writer.Close(); err != nil {
			l.mu.Lock()
			if l.err == nil {
				l.err = err
			}
			l.mu.Unlock()
		}
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

type rotatingWriter struct {
	path        string
	limit, size int64
	backups     int
	file        *os.File
}

func (w *rotatingWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	stat, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	w.file = f
	w.size = stat.Size()
	return nil
}
func (w *rotatingWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	w.file = nil
	if err := os.Remove(w.path + "." + strconv.Itoa(w.backups)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for i := w.backups - 1; i >= 1; i-- {
		if err := os.Rename(w.path+"."+strconv.Itoa(i), w.path+"."+strconv.Itoa(i+1)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Rename(w.path, w.path+".1"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return w.open()
}
func (w *rotatingWriter) Write(data []byte) (int, error) {
	if w.file == nil {
		return 0, errors.New("log file is unavailable")
	}
	if w.size > 0 && w.size+int64(len(data)) > w.limit {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(data)
	w.size += int64(n)
	return n, err
}
func (w *rotatingWriter) Close() error {
	if w.file == nil {
		return nil
	}
	err := w.file.Sync()
	closeErr := w.file.Close()
	w.file = nil
	if err != nil {
		return err
	}
	return closeErr
}
