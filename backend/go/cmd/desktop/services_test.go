package desktop

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDesktopServicesRestartPreservesAddress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	var starts, stops atomic.Int32
	s := newDesktopServices(ctx, listener.Addr().String(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), func(context.Context) (func(), error) {
		if starts.Add(1) == 2 && stops.Load() != 1 {
			return nil, fmt.Errorf("old engine was not stopped first")
		}
		return func() { stops.Add(1) }, nil
	})
	t.Cleanup(s.close)

	require.True(t, s.start(listener))
	waitForServices := func() {
		require.Eventually(t, func() bool {
			ready, err := s.status()
			return ready && err == nil
		}, 3*time.Second, 10*time.Millisecond)
	}
	waitForServices()
	require.True(t, s.start(nil))
	waitForServices()
	resp, err := http.Get("http://" + listener.Addr().String())
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.EqualValues(t, 2, starts.Load())
	require.EqualValues(t, 1, stops.Load())
}

func TestDesktopServicesDrainsBeforeStoppingPython(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	entered := make(chan struct{})
	release := make(chan struct{})
	stopped := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	s := newDesktopServices(context.Background(), listener.Addr().String(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		w.WriteHeader(http.StatusNoContent)
	}), func(context.Context) (func(), error) {
		return sync.OnceFunc(func() {
			select {
			case <-stopped:
			default:
				close(stopped)
			}
		}), nil
	})
	t.Cleanup(s.close)
	defer unblock()
	require.True(t, s.start(listener))
	request := make(chan error, 1)
	go func() {
		response, err := http.Get("http://" + listener.Addr().String())
		if err == nil {
			_ = response.Body.Close()
		}
		request <- err
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("gateway never accepted request")
	}
	require.Eventually(t, func() bool {
		ready, _ := s.status()
		return ready
	}, time.Second, 10*time.Millisecond)
	require.True(t, s.start(nil))
	select {
	case <-stopped:
		t.Error("Python stopped before the response finished")
	case <-time.After(60 * time.Millisecond):
	}
	unblock()
	require.NoError(t, <-request)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("Python was not stopped after the response")
	}
}
