package cpa

import (
	"net"
	"net/http"
	"strings"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
)

var forwardedHeaderOrder = []string{
	"X-Forwarded-For",
	"Forwarded",
	"X-Real-IP",
	"CF-Connecting-IP",
	"True-Client-IP",
}

// extractClientIP 从入站请求头提取客户端 IP，优先使用 X-Forwarded-For。
// 仅返回校验并规范化后的新字符串，不保留宿主借用内存。
func extractClientIP(headers http.Header, metaFallbacks ...string) string {
	for _, name := range forwardedHeaderOrder {
		if ip := extractHeaderIP(headers, name); ip != "" {
			return ip
		}
	}
	for _, raw := range metaFallbacks {
		if ip := parseIPCandidate(raw); ip != "" {
			return ip
		}
	}
	return ""
}

func extractHeaderIP(headers http.Header, name string) string {
	if len(headers) == 0 {
		return ""
	}
	isForwarded := strings.EqualFold(name, "Forwarded")
	for key, values := range headers {
		if !strings.EqualFold(key, name) {
			continue
		}
		for _, v := range values {
			var ip string
			if isForwarded {
				ip = parseForwardedHeader(v)
			} else {
				ip = parseCommaListIP(v)
			}
			if ip != "" {
				return ip
			}
		}
	}
	return ""
}

func parseCommaListIP(raw string) string {
	for part := range strings.SplitSeq(raw, ",") {
		if ip := parseIPCandidate(part); ip != "" {
			return ip
		}
	}
	return ""
}

// parseForwardedHeader 解析 RFC 7239 Forwarded 头中首个有效的 for= 地址。
func parseForwardedHeader(raw string) string {
	for entry := range strings.SplitSeq(raw, ",") {
		for param := range strings.SplitSeq(entry, ";") {
			k, v, ok := strings.Cut(param, "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(k), "for") {
				continue
			}
			if ip := parseIPCandidate(v); ip != "" {
				return ip
			}
		}
	}
	return ""
}

func parseIPCandidate(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 128 {
		return ""
	}
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		v = strings.TrimSpace(v[1 : len(v)-1])
	}
	if strings.HasPrefix(v, "[") {
		if host, _, err := net.SplitHostPort(v); err == nil {
			v = host
		} else if strings.HasSuffix(v, "]") {
			v = v[1 : len(v)-1]
		}
	} else if ip := monitor.ClientIP(v); ip != "" {
		return ip
	} else if host, _, err := net.SplitHostPort(v); err == nil {
		v = host
	}
	return monitor.ClientIP(v)
}
