GO ?= go
NPM ?= npm
ARCH ?= $(shell $(GO) env GOARCH)
GOFLAGS_BUILD := -trimpath -buildvcs=false
FLAGS := -s -w
.PHONY: all setup ui check test linux windows winres service e2e
all: ui service linux

setup:
	cd frontend && $(NPM) ci

ui:
	cd frontend && $(NPM) run build

check:
	cd frontend && $(NPM) run check
	$(GO) vet ./...

test:
	$(GO) test ./...

service:
	$(GO) build $(GOFLAGS_BUILD) -ldflags "$(FLAGS)" -o bin/steadynetd ./cmd/steadynetd

linux:
	GOOS=linux GOARCH=$(ARCH) CGO_ENABLED=1 $(GO) build $(GOFLAGS_BUILD) -tags desktop,production,webkit2_41 -ldflags "$(FLAGS)" -o bin/SteadyNet .

winres:
	$(GO) run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/winres.json --arch $(ARCH)

windows: winres
	GOOS=windows GOARCH=$(ARCH) CGO_ENABLED=0 $(GO) build $(GOFLAGS_BUILD) -tags desktop,production -ldflags "$(FLAGS) -H windowsgui" -o bin/windows-$(ARCH)/SteadyNet.exe .
	GOOS=windows GOARCH=$(ARCH) CGO_ENABLED=0 $(GO) build $(GOFLAGS_BUILD) -ldflags "$(FLAGS)" -o bin/windows-$(ARCH)/steadynetd.exe ./cmd/steadynetd

e2e: ui service
	python3 tests/ui.py
	python3 tests/receivers.py
	python3 tests/device_api.py
