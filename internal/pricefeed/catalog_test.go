package pricefeed

import (
	"bytes"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPriceCache(t *testing.T) {
	catalog, err := parse([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeCache(catalog)
	if err != nil || bytes.Contains(data, []byte("modalities")) || bytes.Contains(data, []byte("gpt-image")) {
		t.Fatal("缓存应只包含筛选后的报价", err)
	}
	got, err := DecodeCache(bytes.NewReader(data))
	if err != nil || !reflect.DeepEqual(got, catalog) {
		t.Fatal("缓存应保留上下文分档、免费和缺失缓存价的区别", err)
	}
	for _, bad := range []string{
		`{}`, string(data) + "{}",
		`{"version":2,"models":{"gpt-demo":[{"input":1,"output":2}]}}`,
		`{"version":1,"models":{"bad label":[{"input":1,"output":2}]}}`,
		`{"version":1,"models":{"gpt-demo":[{"input":1}]}}`,
		`{"version":1,"models":{"gpt-demo":[{"input":1,"output":2,"cache_read":-1}]}}`,
		`{"version":1,"models":{"gpt-demo":[{"after":1,"input":1,"output":2}]}}`,
		`{"version":1,"models":{"gpt-demo":[{"input":1,"output":2},{"after":0,"input":1,"output":2}]}}`,
	} {
		if _, err := DecodeCache(strings.NewReader(bad)); err == nil {
			t.Fatal("接受了无效的价表缓存", bad)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const fixture = `{
  "openai":{"models":{
    "gpt-demo":{"id":"gpt-demo","modalities":{"input":["text","image"],"output":["text"]},
      "cost":{"input":2,"output":5,"cache_read":0,"cache_write":3,
        "context_over_200k":{"input":9,"output":15},
        "tiers":[{"tier":{"type":"context","size":272000},"input":4,"output":8}]}},
    "gpt-image":{"id":"gpt-image","modalities":{"input":["text"],"output":["image"]},"cost":{"input":1,"output":2}},
    "gpt-bad":{"id":"gpt-bad","modalities":{"input":["text"],"output":["text"]},"cost":{"input":-1,"output":2}}
  }},
  "google":{"models":{"gemini-demo":{"id":"gemini-demo","modalities":{"input":["text"],"output":["text"]},
    "cost":{"input":3,"output":6,"context_over_200k":{"input":5,"output":9}}}}},
  "aggregator":{"models":{"gpt-demo":{"id":"gpt-demo","modalities":{"input":["text"],"output":["text"]},"cost":{"input":8,"output":88}}}}
}`

func TestFetch(t *testing.T) {
	catalog, err := fetch(roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != "https://models.dev/api.json" || r.Body != nil || len(r.Header) != 0 {
			t.Fatal("价表请求只能使用固定地址，不得携带宿主数据")
		}
		if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 15*time.Second {
			t.Fatal("缺少超时限制")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fixture))}, nil
	}))
	if err != nil || len(catalog) != 2 {
		t.Fatalf("下载价表：%v，模型数 %d", err, len(catalog))
	}
	gpt := catalog["gpt-demo"]
	if len(gpt) != 2 || gpt[0].Input != 2 || *gpt[0].Read != 0 || *gpt[0].Write != 3 ||
		gpt[1].After != 272000 || gpt[1].Output != 8 || gpt[1].Read != nil {
		t.Fatal("原厂价、缓存价或上下文分档不符")
	}
	if gemini := catalog["gemini-demo"]; len(gemini) != 2 || gemini[1].After != 200000 || gemini[1].Input != 5 {
		t.Fatal("未识别旧版分档")
	}
}

func TestRejectInvalidFeed(t *testing.T) {
	for _, tc := range []struct {
		status int
		length int64
		body   string
	}{
		{302, -1, fixture}, {503, -1, fixture}, {200, maxBytes + 1, fixture},
		{200, -1, fixture + "{}"}, {200, -1, "{}"}, {200, -1, "<html>"},
	} {
		_, err := fetch(roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != endpoint {
				t.Fatal("不应跟随重定向")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://example.invalid/"}},
				ContentLength: tc.length, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}))
		if err == nil {
			t.Errorf("接受了无效响应：%d / %d", tc.status, tc.length)
		}
	}
	for _, cost := range []string{
		`{"input":1}`, `{"input":1,"output":2,"cache_read":-1}`, `{"input":1,"output":2,"reasoning":4}`,
		`{"input":1,"output":2,"tiers":[{"tier":{"type":"other","size":1},"input":2,"output":3}]}`,
		`{"input":1,"output":2,"tiers":[{"tier":{"type":"context","size":1},"input":2}]}`,
	} {
		_, err := parse([]byte(`{"openai":{"models":{"gpt-demo":{"id":"gpt-demo","modalities":{"input":["text"],"output":["text"]},"cost":` + cost + `}}}}`))
		if err == nil {
			t.Errorf("接受了不支持的报价：%s", cost)
		}
	}
}
