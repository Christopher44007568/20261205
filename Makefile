.PHONY: help build run test vet smoke e2e verify clean

ADDR ?= 127.0.0.1:18080
PLAYWRIGHT_DIR ?= /home/hj/pwtest/node_modules/playwright
CHROME_PATH ?= /home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome

help:
	@echo "make build   - 编译 Go 服务到 bin/server"
	@echo "make run     - 本地运行服务（默认 $(ADDR)，端口占用时自动回退随机端口）"
	@echo "make test    - go vet + go test ./..."
	@echo "make smoke   - 先 build 并启动服务，再跑 API 冒烟"
	@echo "make e2e     - 运行 Playwright 端到端（自行启动 bin/server）"
	@echo "make verify  - 全量校验：vet + test + build + smoke + e2e"

build:
	go build -o bin/server ./cmd/server

run: build
	./bin/server -addr $(ADDR)

vet:
	gofmt -l .
	go vet ./...

test: vet
	go test ./...

smoke: build
	PORT=$$(python3 -c "import socket;s=socket.socket();s.bind(('127.0.0.1',0));print(s.getsockname()[1]);s.close()") ; \
	./bin/server -addr 127.0.0.1:$$PORT >/tmp/uid5-smoke.log 2>&1 & \
	SRV=$$!; \
	trap "kill $$SRV 2>/dev/null || true" EXIT; \
	for i in $$(seq 1 30); do curl -sf http://127.0.0.1:$$PORT/api/health >/dev/null && break; sleep 0.3; done; \
	BASE_URL=http://127.0.0.1:$$PORT node scripts/smoke-api.mjs

e2e: build
	PLAYWRIGHT_DIR=$(PLAYWRIGHT_DIR) CHROME_PATH=$(CHROME_PATH) node scripts/e2e.mjs

verify: test build smoke e2e
	@echo "all verification steps passed"

clean:
	rm -rf bin
