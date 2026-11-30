package api

import "testing"

func TestIsAllowedOrigin(t *testing.T) {
	tests := []struct {
		name        string
		origin      string
		requestHost string
		want        bool
	}{
		{name: "missing origin", origin: "", requestHost: "localhost:8080", want: true},
		{name: "vite localhost origin", origin: "http://localhost:5173", requestHost: "localhost:8080", want: true},
		{name: "vite loopback origin", origin: "http://127.0.0.1:5173", requestHost: "localhost:8080", want: true},
		{name: "same host production origin", origin: "https://example.com", requestHost: "example.com", want: true},
		{name: "external origin", origin: "https://example.net", requestHost: "localhost:8080", want: false},
		{name: "malformed origin", origin: "not a url", requestHost: "localhost:8080", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isAllowedOrigin(test.origin, test.requestHost); got != test.want {
				t.Fatalf("isAllowedOrigin(%q, %q) = %v, want %v", test.origin, test.requestHost, got, test.want)
			}
		})
	}
}
