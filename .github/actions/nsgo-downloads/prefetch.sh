#!/usr/bin/env bash
# Puts the files nsgo build downloads by a pinned SHA-256 into nsgo's download cache, $DOWNLOADS, under the names nsgo looks for, so its pinned.fetch (cmd/nsgo/updates.go in NSGo) finds them and makes no request. A file already there with the right SHA-256, as restored from the Actions cache, is kept; a missing one is fetched with curl's retries, as nsgo itself makes one GET and fails the build on any answer but 200.
#
# Environment: NSGO_VERSION, the NSGo version the build uses; DOWNLOADS, nsgo's download directory; FILES, the space-separated pins below to make ready ("appimage-runtime" is the one for the runner's architecture).
set -euo pipefail

# The pins of the NSGo version in go.mod: name nsgo caches the file as, URL and SHA-256, from cmd/nsgo/appimage.go (appImageRuntimes) and cmd/nsgo/updates.go (sparkleRelease, winSparkleRelease). Checked below against that version's source, so an NSGo update that moves a pin fails here and names the line to change instead of silently going back to nsgo's single request.
pin() {
	case "$1" in
	appimage-runtime-x86_64) echo "appimage-runtime-20251108-x86_64 https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d" ;;
	appimage-runtime-aarch64) echo "appimage-runtime-20251108-aarch64 https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-aarch64 00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444" ;;
	sparkle) echo "Sparkle-2.10.1.tar.xz https://github.com/sparkle-project/Sparkle/releases/download/2.10.1/Sparkle-2.10.1.tar.xz 1a856d2a9edb8e628de88121d7be04cf0e2167f8641650b78fca00b14244cf27" ;;
	winsparkle) echo "WinSparkle-0.9.4.zip https://github.com/vslavik/winsparkle/releases/download/v0.9.4/WinSparkle-0.9.4.zip 6037df37fc263bd1650a1c4949681a9d40ffe991d01f35892a406cb5d103c976" ;;
	*) return 1 ;;
	esac
}

sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }

go mod download "github.com/nsgo-dev/nsgo@$NSGO_VERSION"
source_dir="$(go env GOMODCACHE)/github.com/nsgo-dev/nsgo@$NSGO_VERSION"
mkdir -p "$DOWNLOADS"
status=0
for file in $FILES; do
	if [ "$file" = appimage-runtime ]; then
		case "$(uname -m)" in
		x86_64 | amd64) file=appimage-runtime-x86_64 ;;
		aarch64 | arm64) file=appimage-runtime-aarch64 ;;
		*) echo "::error::no AppImage runtime pin for $(uname -m)"; exit 1 ;;
		esac
	fi
	if ! entry=$(pin "$file"); then
		echo "::error file=.github/actions/nsgo-downloads/prefetch.sh::no pin named $file"
		exit 1
	fi
	read -r name url sum <<<"$entry"
	if ! grep -qrF "\"$url\"" "$source_dir/cmd/nsgo" || ! grep -qrF "\"$sum\"" "$source_dir/cmd/nsgo"; then
		echo "::error file=.github/actions/nsgo-downloads/prefetch.sh::NSGo $NSGO_VERSION no longer pins $url with SHA-256 $sum; update $file's pin from its cmd/nsgo source"
		status=1
		continue
	fi
	path="$DOWNLOADS/$name"
	if [ -f "$path" ] && [ "$(sha256 "$path")" = "$sum" ]; then
		echo "$name: cached"
		continue
	fi
	tmp=$(mktemp "$DOWNLOADS/.$name.XXXXXX")
	# --retry-all-errors also retries the HTTP errors GitHub's release storage answers now and then (a 5xx, a 429, or the 618 seen on 2026-11-30), which plain --retry treats as permanent.
	if ! curl -fsSL --retry 6 --retry-delay 5 --retry-max-time 300 --retry-all-errors --connect-timeout 20 --max-time 120 -o "$tmp" "$url"; then
		rm -f "$tmp"
		echo "::error::downloading $url failed after retries"
		status=1
		continue
	fi
	got=$(sha256 "$tmp")
	if [ "$got" != "$sum" ]; then
		rm -f "$tmp"
		echo "::error::$url has SHA-256 $got, not the $sum NSGo pins"
		status=1
		continue
	fi
	mv "$tmp" "$path"
	echo "$name: downloaded"
done
exit "$status"
