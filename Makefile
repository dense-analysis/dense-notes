.PHONY: desktop run test desktop-check android android-check

ANDROID_DIR := packages/mobile/android
APK_DIR := $(ANDROID_DIR)/app/build/outputs/apk

desktop:
	go build -ldflags="-s -w" -o out/dense-notes ./cmd/dense-notes

run: desktop
	./out/dense-notes

test:
	go test ./...
	go vet ./...

desktop-check: desktop
	DENSE_TEST_DESKTOP="$(CURDIR)/out/dense-notes" go test -count=1 -run TestDesktopRoundTrip -v ./packages/notebook

android:
	mkdir -p out/tools $(ANDROID_DIR)/app/libs
	GOBIN="$(CURDIR)/out/tools" go install tool
	PATH="$(CURDIR)/out/tools:$$PATH" gomobile bind -target=android/arm64,android/amd64 -androidapi 28 -ldflags="-s -w" -o $(ANDROID_DIR)/app/libs/notebook.aar ./packages/mobile
	cd $(ANDROID_DIR) && ./gradlew --max-workers=3 :app:assembleDebug :app:assembleDebugAndroidTest :app:lintDebug
	cp $(APK_DIR)/debug/app-debug.apk out/dense-notes-debug.apk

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
