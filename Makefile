.PHONY: desktop run install appimage wayland-check test docs-check desktop-check android android-check

ANDROID_DIR := packages/mobile/android
APK_DIR := $(ANDROID_DIR)/app/build/outputs/apk
PREFIX ?= $(HOME)/.local

desktop:
	go build -ldflags="-s -w" -o out/dense-notes ./cmd/dense-notes

run: desktop
	./out/dense-notes

install: desktop
	sh packaging/install-linux.sh "$(DESTDIR)" "$(PREFIX)"

appimage: desktop
	sh packaging/appimage/build.sh

wayland-check: appimage
	sh packaging/check-wayland.sh

test:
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
	go build -ldflags="-s -w -H windowsgui" -o out/dense-notes.exe ./cmd/dense-notes
