# Build and test the Go core. Run from the repo root.
OUT := $(CURDIR)/out

.PHONY: build desktop desktop-audio test test-full cross ui-assets proto proto-swift apple-names android-core android-core-emulator ios-core ios-sherpa apple-check
build:
	cd core && go build -ldflags "-X main.Version=$$(git describe --always --dirty 2>/dev/null || echo dev)" -o $(OUT)/styli ./cmd/styli

# The desktop app (Wails, cgo): Linux, with WebKitGTK 4.1 and its headers installed.
# Windows and macOS build on their own machines (tags desktop,production only).
desktop:
	cd core/desktop && go build -tags desktop,production,webkit2_41 -ldflags "-X main.version=$$(git describe --always --dirty 2>/dev/null || echo dev)" -o $(OUT)/styli-desktop .

# What the desktop app records and transcribes with, put beside it in out/: styli-audio, whisper-cli and
# THIRD-PARTY-NOTICES.txt, which ship with the app (core/desktop/audio). Needs CMake 3.28 and a C/C++ compiler; it
# downloads the libraries' sources from GitHub the first time. STYLI_AUDIO=out/styli-audio make test tries the real one.
desktop-audio:
	cmake -S core/desktop/audio -B $(OUT)/audio-build -DCMAKE_BUILD_TYPE=Release
	cmake --build $(OUT)/audio-build --config Release -j
	cp $(OUT)/audio-build/styli-audio $(OUT)/audio-build/whisper-cli $(OUT)/audio-build/THIRD-PARTY-NOTICES.txt $(OUT)/

test:
	cd core && go test $(TESTFLAGS) ./...
	cd tools/uiassets && go test ./...
	@if command -v node >/dev/null 2>&1; then NODE_NO_WARNINGS=1 node --test core/internal/web/uitest/; else echo "node not found: skipping the UI helper tests"; fi
	@if [ -d tools/editor/node_modules ]; then cd tools/editor && NODE_NO_WARNINGS=1 node --test test/; else echo "tools/editor: run npm ci to test the editor commands"; fi

# Every fault point and more random seeds (minutes): before installing sync changes.
test-full:
	STYLI_TEST_FULL=1 $(MAKE) test TESTFLAGS="-count=1 -timeout 60m" # never a cached run: Go does not see that the variable changed

# Copy the design system (design/, which is not in the repo) into the web UI.
# Only needed when the design changes; the output is committed.
ui-assets:
	cd tools/uiassets && go run . ../../design ../../core/internal/web/ui/static

# Pure Go (no cgo), so these build from Linux without extra toolchains.
cross:
	cd core && for t in linux/amd64 freebsd/amd64 windows/amd64; do \
		GOOS=$${t%/*} GOARCH=$${t#*/} CGO_ENABLED=0 go build -o $(OUT)/cross-$${t%/*} ./cmd/styli || exit 1; \
		echo "ok $$t"; \
	done

# Regenerate the Go code for proto/ink.proto (the Android build generates its own).
# Needs protoc and protoc-gen-go v1.36.10: go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10
proto:
	cd core && protoc -I ../proto --go_out=. --go_opt=module=styli/core ../proto/ink.proto

# The same for StyliKit (apple/StyliKit/Sources/StyliKit/ink.pb.swift). Needs protoc and protoc-gen-swift from the
# swift-protobuf version in apple/StyliKit/Package.resolved: swift build -c release --product protoc-gen-swift there.
# Tests/StyliKitTests/StyliKitNames.swift: every public StyliKit type, named for the tests (see apple/StyliKit/PORTING.md).
apple-names:
	cd apple/StyliKit && { printf '%s\n' "// On macOS, Foundation brings in old Carbon names (Picture, among others) that clash with StyliKit's types in the tests." "// Every public StyliKit type is named here, so the test target always means StyliKit's. Regenerate after adding a type:" "// see PORTING.md." "@testable import StyliKit" ""; grep -rhoE "^public (final )?(struct|class|enum|protocol) [A-Za-z_][A-Za-z0-9_]*" Sources/StyliKit | awk '{print $$NF}' | sort -u | grep -v RelatedController | sed 's/.*/typealias & = StyliKit.&/'; } > Tests/StyliKitTests/StyliKitNames.swift

proto-swift:
	protoc -I proto --swift_out=Visibility=Public:apple/StyliKit/Sources/StyliKit proto/ink.proto

# The Go core as an Android library (android/app/libs/stylicore.aar, not committed) for the tablet app, arm64 only.
# Needs gomobile and the NDK on this machine: go install golang.org/x/mobile/cmd/gomobile@latest (and gobind), then
# gomobile init, and the NDK unpacked at $(ANDROID_HOME)/ndk/$(NDK_VERSION). Run it again after changing core/mobile.
ANDROID_HOME ?= $(HOME)/Android/Sdk
NDK_VERSION ?= 27.3.13750724
android-core:
	mkdir -p android/app/libs
	cd core && PATH="$$PATH:$$HOME/go/bin" ANDROID_HOME=$(ANDROID_HOME) ANDROID_NDK_HOME=$(ANDROID_HOME)/ndk/$(NDK_VERSION) \
		gomobile bind -target=android/arm64 -androidapi 30 -javapkg app.styli.core -ldflags="-extldflags=-Wl,-z,max-page-size=16384" -o ../android/app/libs/stylicore.aar ./mobile

# The Go core for the x86_64 Android emulator (CI's screenshots): out/stylicore-emulator.aar, used with
# ./gradlew assembleDebug -PstyliCore=$(OUT)/stylicore-emulator.aar. On the emulator the arm64 core only runs through
# Android's ARM translation, where the app closes as it opens.
android-core-emulator:
	mkdir -p $(OUT)
	cd core && PATH="$$PATH:$$HOME/go/bin" ANDROID_HOME=$(ANDROID_HOME) ANDROID_NDK_HOME=$(ANDROID_HOME)/ndk/$(NDK_VERSION) \
		gomobile bind -target=android/amd64 -androidapi 30 -javapkg app.styli.core -o $(OUT)/stylicore-emulator.aar ./mobile

# The Go core as an Apple framework (apple/Frameworks/Stylicore.xcframework, not committed) for the iPad and iPhone app.
# Only on a Mac with Xcode: go install golang.org/x/mobile/cmd/gomobile@latest (and gobind), then gomobile init.
# Swift sees the same API as the tablet's Kotlin: MobileOpen, MobileCore, MobileVersion and so on (see docs/APPLE.md).
# Run it again after changing core/mobile.
IOS_VERSION ?= 17.0
ios-core:
	mkdir -p apple/Frameworks
	cd core && PATH="$$PATH:$$HOME/go/bin" gomobile bind -target=ios,iossimulator -iosversion $(IOS_VERSION) -o ../apple/Frameworks/Stylicore.xcframework ./mobile

# sherpa-onnx (Audire's voice model runner, apple/Styli/Sources/Audire/VoiceEmbedder.swift) and the onnxruntime it
# needs, from sherpa-onnx's v1.13.4 release, each kept only if its SHA-256 is the one GitHub publishes for it.
#   sherpa-onnx 1.13.4    Apache-2.0;  onnxruntime 1.27.0    MIT
SHERPA = https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.4
# macOS has its own BSD sha256sum now, which cannot read the list to check from a pipe: use shasum there.
SHA256 = $(if $(filter Darwin,$(shell uname)),shasum -a 256,sha256sum)
ios-sherpa:
	rm -rf $(OUT)/sherpa && mkdir -p $(OUT)/sherpa apple/Frameworks
	curl -fsSL -o $(OUT)/sherpa/sherpa.zip $(SHERPA)/sherpa-onnx-v1.13.4-ios-no-tts.xcframework.zip
	curl -fsSL -o $(OUT)/sherpa/ort.tar.bz2 $(SHERPA)/sherpa-onnx-v1.13.4-ios-no-tts.tar.bz2
	cd $(OUT)/sherpa && printf '%s  %s\n%s  %s\n' \
		74306ad04310d921ce0ba9b356a349a2020a0eb79994da33e356e67f303e42c6 sherpa.zip \
		dcc5f1748144e88bdb17dfb7b9e5d06d194f478cdb6047adc133f9480c473b1a ort.tar.bz2 | $(SHA256) -c
	rm -rf apple/Frameworks/sherpa-onnx.xcframework apple/Frameworks/onnxruntime.xcframework
	cd apple/Frameworks && unzip -q $(OUT)/sherpa/sherpa.zip
	tar -xjf $(OUT)/sherpa/ort.tar.bz2 -C $(OUT)/sherpa ./build-ios-no-tts/ios-onnxruntime/1.27.0/onnxruntime.xcframework
	mv $(OUT)/sherpa/build-ios-no-tts/ios-onnxruntime/1.27.0/onnxruntime.xcframework apple/Frameworks/

# What can be checked for Apple without a Mac: core/mobile compiles for iOS (pure Go), and gobind can still generate
# the Objective-C headers Swift will import, so a change that breaks the Apple binding shows up on Linux too.
apple-check:
	cd core && GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go build ./mobile
	rm -rf $(OUT)/gobind-objc && mkdir -p $(OUT)/gobind-objc
	cd core && PATH="$$PATH:$$HOME/go/bin" gobind -lang=objc -outdir=$(OUT)/gobind-objc ./mobile
	@echo "ok: core/mobile builds for iOS; headers in $(OUT)/gobind-objc/src/gobind/Mobile.objc.h"
