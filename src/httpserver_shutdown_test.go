package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/azukaar/cosmos-server/src/utils"
)

// streamingHandler keeps a request in flight forever, the way Cosmos' own
// /status/stream and the notification hubs do: the handler never returns while
// the client keeps the connection open. WriteTimeout is 0 in production, so
// nothing else ends it either.
func streamingHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fl, _ := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		if fl != nil {
			fl.Flush()
		}
		<-r.Context().Done()
	})
}

// openStream dials a server and leaves a request in flight.
func openStream(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	fmt.Fprintf(c, "GET /stream HTTP/1.1\r\nHost: cosmos.test\r\nConnection: keep-alive\r\n\r\n")
	r := bufio.NewReader(c)
	if _, err := r.ReadString('\n'); err != nil { // status line => handler is running
		t.Fatalf("stream never started: %v", err)
	}
	return c
}

// trackingListener records whether Close was called, so a test can assert the
// shutdown released the socket without depending on the ephemeral port staying
// unassigned while the rest of the suite binds its own listeners.
type trackingListener struct {
	net.Listener
	mu     sync.Mutex
	closed bool
}

func (l *trackingListener) Close() error {
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	return l.Listener.Close()
}

func (l *trackingListener) wasClosed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed
}

func startTestServer(t *testing.T) (*http.Server, *trackingListener) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tracked := &trackingListener{Listener: ln}
	srv := &http.Server{Handler: streamingHandler()}
	go func() { _ = srv.Serve(tracked) }()
	t.Cleanup(func() { srv.Close() })
	return srv, tracked
}

// The bug: Shutdown waits for in-flight requests, so with a stream open it never
// finishes and the connection is left half-open — the state a tunnel client
// sits on when the process restarts.
func TestUnboundedShutdownBlocksOnStream(t *testing.T) {
	srv, ln := startTestServer(t)
	openStream(t, ln.Addr().String())

	done := make(chan error, 1)
	go func() { done <- srv.Shutdown(context.Background()) }()
	select {
	case err := <-done:
		t.Fatalf("Shutdown returned early (%v); the bug needs it to block", err)
	case <-time.After(1500 * time.Millisecond):
	}
	srv.Close()
}

// The fix: shutdownHTTPServers gives up after the grace period and Close()s,
// which drops in-flight connections so the client sees a FIN and reconnects.
func TestShutdownHTTPServersReturnsAndDropsStreams(t *testing.T) {
	main, mainLn := startTestServer(t)
	redir, redirLn := startTestServer(t)

	const grace = 250 * time.Millisecond

	oldMain, oldRedir := HTTPServer, HTTPServer2
	HTTPServer, HTTPServer2 = main, redir
	t.Cleanup(func() { HTTPServer, HTTPServer2 = oldMain, oldRedir })

	conn := openStream(t, mainLn.Addr().String())
	openStream(t, redirLn.Addr().String())

	start := time.Now()
	shutdownHTTPServers(grace)
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("shutdownHTTPServers took %v — grace not honoured", el)
	}

	// The in-flight stream must be torn down, not left waiting.
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if n, _ := conn.Read(make([]byte, 1)); n > 0 {
		t.Fatal("stream still delivering data after shutdown")
	}

	for _, ln := range []*trackingListener{mainLn, redirLn} {
		if !ln.wasClosed() {
			t.Fatal("listener still open after shutdown — clients would hang")
		}
	}
}

// The hook the full process restart (utils.RestartServer) installs has to be the
// bounded one too: a process exit must not leave a listening socket inherited by
// the next process. RestartServer itself ends in os.Exit, so the hook it calls is
// exercised directly.
func TestShutdownHookIsBounded(t *testing.T) {
	srv, ln := startTestServer(t)
	HTTPServer, HTTPServer2 = srv, nil
	t.Cleanup(func() { HTTPServer, HTTPServer2 = nil, nil })

	openStream(t, ln.Addr().String())

	if utils.HTTPShutdownGrace <= 0 || utils.HTTPShutdownGrace > time.Minute {
		t.Fatalf("HTTPShutdownGrace = %v, want a bounded positive duration", utils.HTTPShutdownGrace)
	}

	const grace = 250 * time.Millisecond
	done := make(chan struct{})
	go func() { shutdownHTTPServers(grace); close(done) }()
	select {
	case <-done:
	case <-time.After(grace + 3*time.Second):
		t.Fatal("shutdown hook never got past the in-flight stream")
	}

	if !ln.wasClosed() {
		t.Fatal("listener still open after the shutdown hook")
	}
}

func TestShutdownHTTPServersWithNoRedirectServer(t *testing.T) {
	srv, ln := startTestServer(t)
	oldMain, oldRedir := HTTPServer, HTTPServer2
	HTTPServer, HTTPServer2 = srv, nil
	t.Cleanup(func() { HTTPServer, HTTPServer2 = oldMain, oldRedir })

	openStream(t, ln.Addr().String())
	shutdownHTTPServers(100 * time.Millisecond)
	if !ln.wasClosed() {
		t.Fatal("HTTP-only restart left the listener open")
	}
}
