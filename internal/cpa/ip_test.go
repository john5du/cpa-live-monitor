package cpa

import (
	"net/http"
	"testing"
)

func TestExtractClientIP(t *testing.T) {
	tests := []struct {
		name    string
		headers http.Header
		meta    []string
		want    string
	}{
		{
			name:    "empty",
			headers: nil,
			want:    "",
		},
		{
			name:    "xff first valid ip",
			headers: http.Header{"X-Forwarded-For": {"192.0.2.10, 198.51.100.1"}},
			want:    "192.0.2.10",
		},
		{
			name:    "xff lowercase header key and skip invalid",
			headers: http.Header{"x-forwarded-for": {"unknown, [2001:db8::5]:44321, 192.0.2.9"}},
			want:    "2001:db8::5",
		},
		{
			name:    "xff with ipv4 port and mapped ipv6",
			headers: http.Header{"X-Forwarded-For": {"::ffff:192.0.2.20"}},
			want:    "192.0.2.20",
		},
		{
			name:    "xff ipv4 with port",
			headers: http.Header{"X-Forwarded-For": {"192.0.2.21:54321"}},
			want:    "192.0.2.21",
		},
		{
			name: "xff takes priority over other headers and meta",
			headers: http.Header{
				"X-Forwarded-For":  {"192.0.2.1"},
				"Forwarded":        {"for=192.0.2.2"},
				"X-Real-IP":        {"192.0.2.3"},
				"CF-Connecting-IP": {"192.0.2.4"},
				"True-Client-IP":   {"192.0.2.5"},
			},
			meta: []string{"192.0.2.6"},
			want: "192.0.2.1",
		},
		{
			name:    "forwarded rfc7239 quoted ipv6",
			headers: http.Header{"forwarded": {`proto=https;for="[2001:db8:cafe::17]:4711";by=203.0.113.43`}},
			want:    "2001:db8:cafe::17",
		},
		{
			name:    "forwarded skips obfuscated token",
			headers: http.Header{"Forwarded": {`for=_hidden, for=198.51.100.17`}},
			want:    "198.51.100.17",
		},
		{
			name:    "x-real-ip fallback",
			headers: http.Header{"x-real-ip": {"10.0.0.8"}},
			want:    "10.0.0.8",
		},
		{
			name:    "cf-connecting-ip fallback",
			headers: http.Header{"CF-Connecting-IP": {"198.51.100.9"}},
			want:    "198.51.100.9",
		},
		{
			name:    "true-client-ip fallback",
			headers: http.Header{"True-Client-IP": {"198.51.100.10"}},
			want:    "198.51.100.10",
		},
		{
			name:    "metadata fallback",
			headers: http.Header{"X-Forwarded-For": {"0.0.0.0, ::"}},
			meta:    []string{"", "192.168.1.42:12345"},
			want:    "192.168.1.42",
		},
		{
			name:    "reject non-ip and secrets",
			headers: http.Header{"X-Forwarded-For": {"sk-synthetic-secret, <script>, 999.999.999.999"}},
			meta:    []string{"bearer token"},
			want:    "",
		},
		{
			name:    "bracketed ipv6 without port",
			headers: http.Header{"Forwarded": {`for="[fe80::1%eth0]"`}},
			want:    "fe80::1",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractClientIP(tc.headers, tc.meta...); got != tc.want {
				t.Fatalf("extractClientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}
