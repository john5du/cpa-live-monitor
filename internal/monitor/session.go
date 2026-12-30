package monitor

import (
	"strings"
)

// 会话内列表最多返回的最近记录条数；汇总始终统计窗口内全部匹配记录。
const maxSessionItems = 200

// 会话标识只用于展示和内存分组，内部关联与筛选一律使用 s.key 生成的 HMAC。
// 允许宿主会话前缀（claude:、codex:、ctx:v1: 等）和 BoundSessionIdentity 的 # 分隔符，
// 拒绝空白、路径、URL 参数与凭据特征，不套用会拦截 64 位哈希的 privatePattern。
func sessionText(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 256 {
		return ""
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		if i > 0 && (c == '-' || c == '.' || c == '_' || c == ':' || c == '#') {
			continue
		}
		return ""
	}
	lower := strings.ToLower(v)
	for _, bad := range [...]string{"sk-", "ghp_", "gho_", "ghs_", "github_pat_", "bearer"} {
		if strings.Contains(lower, bad) {
			return ""
		}
	}
	return strings.Clone(v)
}
