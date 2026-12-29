#!/bin/sh
# Native Apple Silicon build. All build tools and dependencies stay in a private
# staging directory. The resulting executable only loads macOS system libraries.
set -eu
test "$#" = 1 || { echo "Usage: $0 OUTPUT" >&2; exit 2; }
test "$(uname -m)" = arm64 || { echo 'Build the macOS release on Apple Silicon.' >&2; exit 1; }
mkdir -p "$1"
out=$(cd "$1" && pwd)
key=$(shasum -a 256 "$0" | cut -d ' ' -f1)
if test -x "$out/ffmpeg" && test -s "$out/licenses/SOURCES.txt" && test -f "$out/.recipe" &&
   test "$(cat "$out/.recipe")" = "$key"; then
    exit 0
fi

work=$(mktemp -d /private/tmp/knopka-ffmpeg.XXXXXXXX)
trap 'rm -rf "$work"' EXIT
cd "$work"
prefix="$work/prefix"
export MACOSX_DEPLOYMENT_TARGET=13.0
export PKG_CONFIG_LIBDIR="$prefix/lib/pkgconfig" PKG_CONFIG_PATH=
jobs=${JOBS:-6}

fetch() {
    curl --fail --silent --show-error --location --retry 3 --proto '=https' --output "$1.tar" "$2"
    printf '%s  %s.tar\n' "$3" "$1" | shasum -a 256 -c -
    mkdir "$1"
    tar -xf "$1.tar" -C "$1" --strip-components=1
    printf '%s  %s\n' "$3" "$2" >> SOURCES.txt
}

fetch ffmpeg https://ffmpeg.org/releases/ffmpeg-9.0.2.tar.xz \
    8c3850283eb25fa026482078a04051e0be17347b09ef81a0849bec15a96e002e
rev=b35605ace3ddf7c1a5d67a2eb553f034aef41d55
fetch x264 "https://code.videolan.org/videolan/x264/-/archive/$rev/x264-$rev.tar.gz" \
    cd71a7515b0e9a012e1ac9b1f8415bebcaf6fc97d4db32286642ac4c0fbe24f9
fetch dav1d https://code.videolan.org/videolan/dav1d/-/archive/1.5.4/dav1d-1.5.4.tar.bz2 \
    2abfb0c89212e6e4733a54e0ae509ec00a5b845a6360946f918806e14aedb011
fetch pkgconf https://distfiles.ariadne.space/pkgconf/pkgconf-2.5.1.tar.xz \
    cd05c9589b9f86ecf044c10a2269822bc9eb001eced2582cfffd658b0a50c243

# The Command Line Tools supply Python. No system pip installs or Homebrew.
cat > tools.txt <<'TOOLS'
meson==1.10.1 --hash=sha256:fe43d1cc2e6de146fbea78f3a062194bcc0e779efc8a0f0d7c35544dfb86731f
ninja==1.13.0 --hash=sha256:fa2a8bfc62e31b08f83127d1613d10821775a0eb334197154c4d6067b7068ff1
TOOLS
/usr/bin/python3 -m venv tools
tools/bin/pip install --disable-pip-version-check --no-cache-dir --no-deps \
    --only-binary=:all: --require-hashes -r tools.txt
export PATH="$work/tools/bin:/usr/bin:/bin:/usr/sbin:/sbin"

(
    cd pkgconf
    ./configure --prefix="$prefix" --disable-shared --enable-static
    make -j"$jobs"
    make install
)
(
    cd x264
    ./configure --prefix="$prefix" --enable-static --disable-cli --disable-opencl \
        --bit-depth=8 --disable-avs --disable-lavf --disable-ffms --disable-gpac \
        --disable-lsmash --extra-cflags=-Os
    make -j"$jobs"
    make install
)
meson setup dav-build dav1d --prefix="$prefix" --default-library=static \
    --buildtype=release -Denable_tools=false -Denable_tests=false -Denable_examples=false
ninja -C dav-build -j"$jobs" install

# Decode local SIQ media. Only encode the two compatibility formats.
cd ffmpeg
./configure --prefix="$prefix" --pkg-config="$prefix/bin/pkgconf" --pkg-config-flags=--static \
  --disable-shared --enable-static --disable-autodetect --enable-small --disable-debug \
  --disable-doc --disable-network --disable-avdevice --disable-ffplay --disable-ffprobe \
  --disable-everything --enable-gpl --enable-libx264 --enable-libdav1d --enable-zlib --enable-bzlib \
  --enable-protocol=file,fd,pipe --enable-muxer=ipod,mp4 \
  --enable-demuxer=wav,mp3,flac,ogg,aac,ac3,aiff,ape,wv,opus,amr,mov,matroska,asf,avi,mpegps,mpegts,flv,rm \
  --enable-parser=aac,aac_latm,ac3,av1,dca,flac,h263,h264,hevc,mjpeg,mpeg4video,mpegaudio,mpegvideo,opus,vorbis,vp8,vp9,vc1 \
  --enable-bsf=aac_adtstoasc,extract_extradata,h264_mp4toannexb,hevc_mp4toannexb \
  --enable-decoder=libdav1d,h264,hevc,vp8,vp9,vp6,vp6f,prores,theora,vc1,wmv1,wmv2,wmv3,msmpeg4v1,msmpeg4v2,msmpeg4v3,h263,h263p,mpeg1video,mpeg2video,mpeg4,mjpeg,rawvideo,flv,rv10,rv20,rv30,rv40 \
  --enable-decoder=aac,aac_latm,ac3,eac3,dca,alac,amrnb,amrwb,ape,flac,mp1,mp2,mp3,mp3float,opus,vorbis,wavpack,wmav1,wmav2,wmapro,wmalossless,cook,atrac3,adpcm_ima_wav,adpcm_ima_qt,adpcm_ms,pcm_* \
  --enable-encoder=aac,libx264 --enable-filter=scale,aresample \
  --extra-cflags="-I$prefix/include" --extra-ldflags="-L$prefix/lib -Wl,-dead_strip"
make -j"$jobs" ffmpeg
if otool -L ./ffmpeg | tail -n +2 | grep -Ev '^[[:space:]]+(/System/Library/|/usr/lib/)'; then
    echo 'Found an external library in the FFmpeg binary' >&2
    exit 1
fi
mkdir -p "$out/licenses"
cp COPYING.GPLv2 "$out/licenses/FFmpeg-GPLv2.txt"
cp ../x264/COPYING "$out/licenses/x264.txt"
cp ../dav1d/COPYING "$out/licenses/dav1d.txt"
cp ../SOURCES.txt "$out/licenses/SOURCES.txt"
install -m 755 ffmpeg "$out/ffmpeg"
printf '%s\n' "$key" > "$out/.recipe"
