.PHONY: dev build release clean install-deps macos-pkg linux-pkg windows-pkg

BINARY=pp-ssh-proxy
VERSION=1.0.0
LDFLAGS=-ldflags "-X main.version=$(VERSION)"

dev:
	@echo "Starting backend on :8080..."
	go run . &
	@echo "Starting frontend on :5173..."
	cd web && npm run dev

build:
	cd web && npm run build
	go build $(LDFLAGS) -o $(BINARY) .

# === Release builds ===

release: clean
	cd web && npm run build
	@mkdir -p dist
	GOOS=darwin  GOARCH=amd64 go build $(LDFLAGS) -o dist/$(BINARY)-$(VERSION)-darwin-amd64 .
	GOOS=darwin  GOARCH=arm64 go build $(LDFLAGS) -o dist/$(BINARY)-$(VERSION)-darwin-arm64 .
	GOOS=linux   GOARCH=amd64 go build $(LDFLAGS) -o dist/$(BINARY)-$(VERSION)-linux-amd64 .
	GOOS=linux   GOARCH=arm64 go build $(LDFLAGS) -o dist/$(BINARY)-$(VERSION)-linux-arm64 .
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o dist/$(BINARY)-$(VERSION)-windows-amd64.exe .
	@echo "✓ Release binaries built in dist/"

# === macOS .app bundle ===

macos-pkg: build
	@mkdir -p dist/PP-SSH-Proxy.app/Contents/{MacOS,Resources}
	@cp $(BINARY) dist/PP-SSH-Proxy.app/Contents/MacOS/
	@echo '<?xml version="1.0" encoding="UTF-8"?>' > dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '<plist version="1.0"><dict>' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '<key>CFBundleName</key><string>PP-SSH Proxy</string>' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '<key>CFBundleIdentifier</key><string>com.pp-ssh-proxy.manager</string>' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '<key>CFBundleVersion</key><string>$(VERSION)</string>' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '<key>CFBundleExecutable</key><string>$(BINARY)</string>' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '<key>LSUIElement</key><true/>' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo '</dict></plist>' >> dist/PP-SSH-Proxy.app/Contents/Info.plist
	@echo "✓ macOS .app bundle created in dist/PP-SSH-Proxy.app"

# === Linux package (.tar.gz with install script) ===

linux-pkg: build
	@mkdir -p dist/pp-ssh-proxy-$(VERSION)-linux
	@cp $(BINARY) dist/pp-ssh-proxy-$(VERSION)-linux/
	@echo '#!/bin/bash' > dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'set -e' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'INSTALL_DIR="$${HOME}/.local/bin"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'mkdir -p "$$INSTALL_DIR"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'cp pp-ssh-proxy "$$INSTALL_DIR/"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'chmod +x "$$INSTALL_DIR/pp-ssh-proxy"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo '' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo '# Create desktop entry' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'DESKTOP_DIR="$${HOME}/.local/share/applications"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'mkdir -p "$$DESKTOP_DIR"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'cat > "$$DESKTOP_DIR/pp-ssh-proxy.desktop" << EOF' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo '[Desktop Entry]' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'Name=PP-SSH Proxy' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'Comment=Multi-hop SSH Proxy Manager' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'Exec=$$HOME/.local/bin/pp-ssh-proxy' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'Terminal=false' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'Type=Application' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'Categories=Network;' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'EOF' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo '' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'echo "✓ PP-SSH Proxy installed!"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'echo "Run: pp-ssh-proxy"' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@echo 'echo "Or find it in your application menu."' >> dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@chmod +x dist/pp-ssh-proxy-$(VERSION)-linux/install.sh
	@cd dist && tar czf pp-ssh-proxy-$(VERSION)-linux.tar.gz pp-ssh-proxy-$(VERSION)-linux
	@rm -rf dist/pp-ssh-proxy-$(VERSION)-linux
	@echo "✓ Linux package: dist/pp-ssh-proxy-$(VERSION)-linux.tar.gz"

# === Windows (GUI mode, no console) ===

windows-pkg:
	cd web && npm run build
	@mkdir -p dist
	GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui -X main.version=$(VERSION)" -o dist/$(BINARY)-$(VERSION)-windows-amd64.exe .
	@echo "✓ Windows binary (no console): dist/$(BINARY)-$(VERSION)-windows-amd64.exe"

clean:
	rm -rf dist/ web/dist/ $(BINARY)

install-deps:
	go mod tidy
	cd web && npm install

# === Build all packages ===

all-pkg: macos-pkg linux-pkg windows-pkg
	@echo ""
	@echo "✓ All packages built in dist/:"
	@ls -lh dist/
