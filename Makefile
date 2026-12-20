.PHONY: desktop run install appimage wayland-check test docs-check desktop-check android android-check

ANDROID_DIR := packages/mobile/android
APK_DIR := $(ANDROID_DIR)/app/build/outputs/apk
PREFIX ?= $(HOME)/.local

# Run the packaging tool on the build host even for cross-compilation.
DESKTOP_BUILD = go run ./packaging/desktop
ifneq ($(shell go env GOHOSTOS),windows)
DESKTOP_BUILD := GOOS=$(shell go env GOHOSTOS) GOARCH=$(shell go env GOHOSTARCH) $(DESKTOP_BUILD)
endif

desktop:
	$(DESKTOP_BUILD) -os $(shell go env GOOS) -arch $(shell go env GOARCH)

run: desktop
	./out/dense-notes

install: desktop
	sh packaging/install-linux.sh "$(DESTDIR)" "$(PREFIX)"

appimage: desktop
	sh packaging/appimage/build.sh

wayland-check: appimage
	sh packaging/check-wayland.sh

test:
	go mod tidy -diff
	go test ./...
	go vet ./...

docs-check:
	@if git grep --untracked -nIE '.{81}' -- ':(icase)*.md' ':(icase)*.markdown'; then \
		echo "Wrap the Markdown lines above at 80 characters." >&2; exit 1; \
	else test $$? -eq 1; fi

desktop-check: desktop
	DENSE_TEST_DESKTOP="$(CURDIR)/out/dense-notes" go test -count=1 -run TestDesktopRoundTrip -v ./packages/notebook

.PHONY: android-bind android-release
android-bind:
	mkdir -p out/tools $(ANDROID_DIR)/app/libs
	GOBIN="$(CURDIR)/out/tools" go install tool
	PATH="$(CURDIR)/out/tools:$$PATH" gomobile bind -target=android/arm64,android/amd64 -androidapi 28 -trimpath -ldflags="-s -w -extldflags=-Wl,--pack-dyn-relocs=android+relr,--use-android-relr-tags" -o $(ANDROID_DIR)/app/libs/notebook.aar ./packages/mobile

android: android-bind
	cd $(ANDROID_DIR) && ./gradlew --max-workers=3 :app:assembleDebug :app:assembleDebugAndroidTest :app:lintDebug
	cp $(APK_DIR)/debug/app-debug.apk out/dense-notes-debug.apk

android-release:
	sh packaging/android-release.sh

android-check: android
	adb install -r $(APK_DIR)/debug/app-debug.apk
	adb install -r $(APK_DIR)/androidTest/debug/app-debug-androidTest.apk
	DENSE_TEST_ANDROID=1 go test -timeout=6m -count=1 -run TestAndroidRoundTrip -v ./packages/notebook

.PHONY: macos windows
macos: desktop
	mkdir -p "out/Dense Notes.app/Contents/MacOS" "out/Dense Notes.app/Contents/Resources"
	cp out/dense-notes "out/Dense Notes.app/Contents/MacOS/dense-notes"
	cp packaging/Info.plist "out/Dense Notes.app/Contents/"
	cp packaging/AppIcon.icns "out/Dense Notes.app/Contents/Resources/"
	codesign -s - --force "out/Dense Notes.app"

windows:
	$(DESKTOP_BUILD) -os windows -arch $(shell go env GOARCH) -o out/dense-notes.exe
