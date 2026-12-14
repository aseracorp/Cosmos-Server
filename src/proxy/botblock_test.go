package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBotDetectionMiddlewareEmptyUserAgent(t *testing.T) {
	blocked := BotDetectionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{
			name:    "request with no User-Agent is blocked",
			headers: nil,
			want:    http.StatusForbidden,
		},
		{
			// Go, Bun and undici send this exact shape: a correct handshake and
			// no User-Agent. Blocking it locks an app out of its own route.
			name: "websocket handshake with no User-Agent is allowed",
			headers: map[string]string{
				"Connection":            "Upgrade",
				"Upgrade":               "websocket",
				"Sec-WebSocket-Version": "13",
				"Sec-WebSocket-Key":     "dGhlIHNhbXBsZSBub25jZXI=",
			},
			want: http.StatusOK,
		},
		{
			// The bot list matches the User-Agent verbatim, hence the exact
			// entry here. Looser matching is a separate question.
			name: "websocket handshake from a named bot is still blocked",
			headers: map[string]string{
				"Connection":            "Upgrade",
				"Upgrade":               "websocket",
				"Sec-WebSocket-Version": "13",
				"Sec-WebSocket-Key":     "dGhlIHNhbXBsZSBub25jZXI=",
				"User-Agent":            "python",
			},
			want: http.StatusForbidden,
		},
		{
			// Upgrade alone is not a handshake
			name:    "incomplete handshake with no User-Agent is blocked",
			headers: map[string]string{"Upgrade": "websocket"},
			want:    http.StatusForbidden,
		},
		{
			name:    "request with a User-Agent is allowed",
			headers: map[string]string{"User-Agent": "Mozilla/5.0"},
			want:    http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/websocket", nil)
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			blocked.ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Errorf("got %d, want %d (body %q)", w.Code, tt.want, w.Body.String())
			}
		})
	}
}
