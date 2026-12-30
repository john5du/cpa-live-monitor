package cpa

import (
	"strings"
)

// inferredSession 判断 canonical_session_id 是否为宿主回退推断的标识而非客户端显式会话。
// 前缀口径对齐 CPA 的 ExplicitRequestSessionID / isContentHashSessionID：
// derived:、ctx:v1:（及旧 ctx:）、lcp:（含 lcp:v1:）、msg: 均为内容或前缀推断值；
// 另外与 lcp_affinity_session_id 相等的值也是 LCP 路由推断身份。
func inferredSession(id, lcp string) bool {
	v := strings.TrimSpace(id)
	if v == "" {
		return false
	}
	if lcp != "" && v == lcp {
		return true
	}
	lower := strings.ToLower(v)
	for _, prefix := range [...]string{"derived:", "ctx:", "lcp:", "msg:"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
