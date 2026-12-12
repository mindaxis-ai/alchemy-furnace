package desktop

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"sync"
	"time"
)

// desktopServices owns the loopback listener and embedded Python process.
type desktopServices struct {
	ctx         context.Context
	cancel      context.CancelFunc
	addr        string
	handler     http.Handler
	startPython func(context.Context) (func(), error)

	mu      sync.Mutex
	pending chan struct{}
	closed  bool
	lastErr error
	server  *http.Server
	stop    func()
}

func newDesktopServices(ctx context.Context, addr string, handler http.Handler, startPython func(context.Context) (func(), error)) *desktopServices {
	ctx, cancel := context.WithCancel(ctx)
	return &desktopServices{ctx: ctx, cancel: cancel, addr: addr, handler: handler, startPython: startPython}
}

func (s *desktopServices) status() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && s.pending == nil && s.server != nil && s.stop != nil, s.lastErr
}

func (s *desktopServices) start(listener net.Listener) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.pending != nil {
		return false
	}
	s.pending = make(chan struct{})
	s.lastErr = nil
	go s.run(listener)
	return true
}

func (s *desktopServices) run(listener net.Listener) {
	s.stopRunning()

	if err := s.ctx.Err(); err != nil {
		if listener != nil {
			_ = listener.Close()
		}
		s.complete(err)
		return
	}
	if listener == nil {
		var err error
		listener, err = net.Listen("tcp", s.addr)
		if err != nil {
			s.complete(err)
			return
		}
	}

	server := &http.Server{Handler: s.handler}
	s.mu.Lock()
	s.server = server
	s.mu.Unlock()
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[炼丹炉] 桌面网关退出: %v", err)
			s.mu.Lock()
			if s.server == server {
				s.server = nil
				s.lastErr = err
			}
			s.mu.Unlock()
		}
	}()

	stop, err := s.startPython(s.ctx)
	s.mu.Lock()
	s.stop = stop
	s.mu.Unlock()
	s.complete(err)
}

func (s *desktopServices) complete(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.lastErr = err
		log.Printf("[炼丹炉] 服务启动失败: %v", err)
	}
	close(s.pending)
	s.pending = nil
}

func (s *desktopServices) stopRunning() {
	s.mu.Lock()
	server, stop := s.server, s.stop
	s.server, s.stop = nil, nil
	s.mu.Unlock()

	if server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("[炼丹炉] 网关收尾超时: %v", err)
			_ = server.Close()
		}
		cancel()
	}
	if stop != nil {
		stop()
	}
}

func (s *desktopServices) cancelStartup() {
	s.mu.Lock()
	s.closed = true
	s.cancel()
	pending := s.pending
	s.mu.Unlock()
	if pending != nil {
		<-pending
	}
}

func (s *desktopServices) stopForUpdate() {
	s.cancelStartup()
	s.mu.Lock()
	stop := s.stop
	s.stop = nil
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (s *desktopServices) close() {
	s.cancelStartup()
	s.stopRunning()
}
