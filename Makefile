# govrs build orchestration.
#
# Typical first-time setup:
#   make deps        # install C++ dependencies (Homebrew)
#   make bridge      # build libvrs + the cgo bridge shared library
#   make test        # CGO build + run Go tests
#
# `make bridge` implies `make libvrs`, which builds the VRS C++ library from
# $(VRS_SRC) and installs it into $(VRS_INSTALL).

VRS_SRC      ?= $(abspath ../vrs)
VRS_INSTALL  := $(abspath third_party/vrs-install)
VRS_BUILD    := build/vrs
BRIDGE_BUILD := bridge/build

CMAKE ?= cmake
HOMEBREW_PREFIX := $(shell brew --prefix)
# Use Ninja when available; otherwise fall back to Unix Makefiles.
GENERATOR := $(shell command -v ninja >/dev/null 2>&1 && echo Ninja || echo "Unix Makefiles")

export CGO_ENABLED := 1

# Sentinel file proving the install completed (a core archive).
VRS_SENTINEL := $(VRS_INSTALL)/lib/libvrslib.a

.PHONY: all deps libvrs bridge build test examples clean distclean

all: bridge build

deps:
	brew install boost fmt lz4 zstd xxhash rapidjson libpng jpeg-turbo eigen ninja

libvrs: $(VRS_SENTINEL)

$(VRS_SENTINEL):
	$(CMAKE) -S "$(VRS_SRC)" -B "$(VRS_BUILD)" -G "$(GENERATOR)" \
		-DCMAKE_BUILD_TYPE=Release \
		-DCMAKE_POSITION_INDEPENDENT_CODE=ON \
		-DCMAKE_PREFIX_PATH="$(HOMEBREW_PREFIX)" \
		-DBUILD_TOOLS=OFF -DBUILD_SAMPLES=OFF -DBUILD_WITH_XPRS=OFF \
		-DUNIT_TESTS=OFF \
		-DCMAKE_INSTALL_PREFIX="$(VRS_INSTALL)"
	$(CMAKE) --build "$(VRS_BUILD)" --parallel
	$(CMAKE) --install "$(VRS_BUILD)"

bridge: libvrs
	$(CMAKE) -S bridge -B "$(BRIDGE_BUILD)" -G "$(GENERATOR)" \
		-DCMAKE_BUILD_TYPE=Release \
		-DVRS_INSTALL_DIR="$(VRS_INSTALL)" \
		-DHOMEBREW_PREFIX="$(HOMEBREW_PREFIX)"
	$(CMAKE) --build "$(BRIDGE_BUILD)" --parallel

build: bridge
	go build ./...

test: bridge
	go test ./...

examples: bridge
	go build -o bin/dump ./examples/dump
	go build -o bin/create ./examples/create

clean:
	rm -rf "$(BRIDGE_BUILD)" bin

distclean: clean
	rm -rf "$(VRS_BUILD)" "$(VRS_INSTALL)"
