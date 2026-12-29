#!/bin/sh
set -euo pipefail
cd "$(dirname "$0")/../.."

app=${APP_PATH:-release/Кнопка.app}
server=${1:-build/knopka-macos}
helper=build/ffmpeg/macos
macos="$app/Contents/MacOS"
resources="$app/Contents/Resources"
test -f "$server" || { echo "Сначала соберите $server" >&2; exit 1; }
mkdir -p "$macos" "$resources"
work=$(mktemp -d build/.knopka.XXXXXX)
trap 'rm -rf "$work"' EXIT
install -m 755 "$server" "$work/knopka-server"
install -m 755 "$helper/ffmpeg" "$work/ffmpeg"
codesign --force --sign - "$work/ffmpeg"
xcrun clang -arch "$(lipo -archs "$server")" -Os -Wall -mmacosx-version-min=13.0 -fobjc-arc -framework Cocoa \
    packaging/macos/main.m -o "$work/Knopka"

# Identify the embedded site/server and the native launcher, independently
# of the build directory and the time the package was assembled.
build=$(cat "$work/knopka-server" "$work/Knopka" "$work/ffmpeg" packaging/macos/Info.plist | shasum -a 256 | cut -c 1-12)
cp packaging/macos/Info.plist "$work/Info.plist"
plutil -insert KnopkaBuild -string "$build" "$work/Info.plist"
if [ -n "${SOURCE_DATE_EPOCH:-}" ]; then
    built_at=$(date -u -r "$SOURCE_DATE_EPOCH" '+%d.%m.%Y %H:%M UTC')
else
    built_at=$(date '+%d.%m.%Y %H:%M')
fi
plutil -insert KnopkaBuiltAt -string "$built_at" "$work/Info.plist"

# Include both standard and Retina representations of the mascot.
(
    setdir="$work/Knopka.iconset"
    mkdir "$setdir"
    sips -s format png -Z 940 web/public/tv.webp --out "$work/tv.png" >/dev/null
    sips -p 1024 1024 --padColor EFF4FF "$work/tv.png" --out "$work/icon.png" >/dev/null
    for px in 16 32 128 256 512; do
        sips -z "$px" "$px" "$work/icon.png" --out "$setdir/icon_${px}x${px}.png" >/dev/null
        retina=$((px * 2))
        sips -z "$retina" "$retina" "$work/icon.png" --out "$setdir/icon_${px}x${px}@2x.png" >/dev/null
    done
    iconutil -c icns "$setdir" -o "$work/Knopka.icns"
)
# Replace the files instead of writing to binaries mapped by a running game.
codesign --force --sign - "$work/knopka-server"
mkdir -p "$resources/licenses"
cp -R "$helper/licenses/." "$resources/licenses/"
mv -f "$work/ffmpeg" "$macos/ffmpeg"
mv -f "$work/knopka-server" "$macos/knopka-server"
mv -f "$work/Knopka" "$macos/Knopka"
mv -f "$work/Knopka.icns" "$resources/Knopka.icns"
mv -f "$work/Info.plist" "$app/Contents/Info.plist"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
echo "$app"
