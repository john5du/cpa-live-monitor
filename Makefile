.PHONY: check fmt-check frontend linux-amd64 linux-arm64 package package-linux-amd64 package-linux-arm64
.PHONY: integration integration-linux-amd64 integration-linux-arm64

export GOWORK := off

check: frontend fmt-check
	go mod tidy -diff
	go mod verify
	go vet ./...
	go vet -tags integration ./integration
	go test ./...
	go test -race ./...
	node --test frontend/tests/*.test.js scripts/*.test.mjs
	node --check integration/browser.js
	node --check integration/embedded.js

# 重新安装依赖并构建嵌入到 internal/web/dist 的静态资源，产物不入库。
frontend:
	cd frontend && npm ci --no-audit --no-fund && npm run build

fmt-check:
	@files="$$(gofmt -l *.go cmd internal integration)" || exit 1; \
	if [ -n "$$files" ]; then printf '请先执行 gofmt：\n%s\n' "$$files"; exit 1; fi

# 每个构建目录对应一个目标架构。跨平台时用 CC 指定目标 glibc 工具链。
linux-amd64 linux-arm64: linux-%: frontend
	CGO_ENABLED=0 go test -count=1 .
	mkdir -p dist
	CGO_ENABLED=1 GOOS=linux GOARCH=$* GOAMD64=v1 GOARM64=v8.0 go build -trimpath -buildvcs=false -buildmode=c-shared -ldflags='-s -w' -o dist/live-monitor.so ./cmd/live-monitor
	cd dist && shasum -a 256 live-monitor.so > live-monitor.so.sha256

package: package-linux-amd64

package-linux-amd64 package-linux-arm64: package-linux-%: linux-%
	bash scripts/package.sh $*

INTEGRATION_TEST := go test -tags integration -count=1 -v ./integration

integration:
	$(INTEGRATION_TEST)

# 用 go.mod 固定的 CPA 作为独立宿主，加载从实际发布包中提取的动态库。
integration-linux-amd64 integration-linux-arm64: integration-linux-%:
	@test "$$(go env GOHOSTOS)/$$(go env GOHOSTARCH)" = "linux/$*" || { echo "请在 Linux $* 上运行宿主测试" >&2; exit 1; }
	$(MAKE) package-linux-$*
	cd "$$(go list -m -f '{{.Dir}}' github.com/router-for-me/CLIProxyAPI/v8)" && CGO_ENABLED=1 go build -trimpath -o "$(CURDIR)/dist/cpa-test" ./cmd/server
	@set -eu; tmp=$$(mktemp -d "$(CURDIR)/dist/.test.XXXXXXXX"); \
	trap 'rm -f "$$tmp/live-monitor.so"; rmdir "$$tmp"' EXIT; \
	unzip -p "dist/live-monitor_$$(cat VERSION)_linux_$*.zip" live-monitor.so > "$$tmp/live-monitor.so"; \
	cmp dist/live-monitor.so "$$tmp/live-monitor.so"; \
	CPA_BIN="$(CURDIR)/dist/cpa-test" CPA_PLUGIN="$$tmp/live-monitor.so" $(INTEGRATION_TEST)
