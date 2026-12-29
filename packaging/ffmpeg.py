"""Install a pinned, standalone x64 FFmpeg into the release staging directory."""

import hashlib
import io
import subprocess
import sys
import tarfile
from pathlib import Path
from zipfile import ZipFile

# imageio-ffmpeg 0.8.2 mirrors these builds as wheels. Extract the executable
# only. Verify it against tools/ffmpeg-sources.json from the same release.
builds = {
    "windows": (
        "https://files.pythonhosted.org/packages/d9/07/73b19acba7237928a8199c5526d9370b842bf51db457c4cbe835d7d2b9cd/imageio_ffmpeg-0.8.2-py3-none-win_amd64.whl",
        "c5d528e1daa9c17c71d7a600c31e1a0983ca739a20dd014159b2b7431b0b1ea7",
        "ffmpeg-win-x86_64-v9.0.2.exe",
        "3256173f3f8bffd7df12227c68adf68025edb1832273a9530688a7bb1ed8edec",
        "https://github.com/GyanD/codexffmpeg/releases/tag/9.0.2",
        "946fcce07b6dcd0331c8cc609192aeff5e1924f8",
        "0aa2b1de2a5698b20a23e93d539a9a8e82ca0117496c5bdf05d198805f42bb3b",
    ),
    "linux": (
        "https://files.pythonhosted.org/packages/5d/14/3b70aad546d18016d41ab45f41046ea0ab857a9b353fdf12f3f07a7a6f15/imageio_ffmpeg-0.8.2-py3-none-manylinux_2_28_x86_64.whl",
        "4749aa8d7c46c0c194373e97d0dba0b8cee66cd1c4fcea84a91ac37d46f79dc1",
        "ffmpeg-linux-x86_64-v9.0.2",
        "0d709a0bed1a43f24cd2c420878c63afea4580671b6949ad19ed124572f3bc3d",
        "https://github.com/BtbN/FFmpeg-Builds/releases/tag/autobuild-2026-09-30-13-08",
        "2a571b606854520cf89804d8030c8b328e621689",
        "f02fc0809a13f37e3d4e1f74254d07e035a5ef01a6d91e727b915b1764d97540",
    ),
}


def verified(url, sha256):
    path = Path("build/ffmpeg") / url.split("/")[-1]
    path.parent.mkdir(parents=True, exist_ok=True)
    data = path.read_bytes() if path.exists() else None
    if data is None or hashlib.sha256(data).hexdigest() != sha256:
        data = subprocess.check_output(["curl", "-fsSL", "--retry", "3", url])
        if hashlib.sha256(data).hexdigest() != sha256:
            raise ValueError(f"Checksum mismatch for {url}")
        path.write_bytes(data)
    return data


def install(platform):
    url, digest, member, expected, origin, revision, _ = builds[platform]
    with ZipFile(io.BytesIO(verified(url, digest))) as wheel:
        binary = wheel.read("imageio_ffmpeg/binaries/" + member)
    if hashlib.sha256(binary).hexdigest() != expected:
        raise ValueError(f"Checksum mismatch for {member}")
    license_text = verified(
        "https://raw.githubusercontent.com/FFmpeg/FFmpeg/n9.0.2/COPYING.GPLv3",
        "8ceb4b9ee5adedde47b31e975c1d90c73ad27b6b165a1dcd80c7c545eb65b903",
    )
    out = Path("build") / platform / "libexec"
    out.mkdir(parents=True, exist_ok=True)
    target = out / ("ffmpeg.exe" if platform == "windows" else "ffmpeg")
    target.write_bytes(binary)
    target.chmod(0o755)
    notice = (
        "FFmpeg 9.0.2 (GPL-3.0-or-later)\nCopyright (c) the FFmpeg developers\n"
        f"{origin}\nhttps://github.com/FFmpeg/FFmpeg/archive/{revision}.tar.gz\n"
        "https://github.com/imageio/imageio-ffmpeg/blob/v0.8.2/tools/ffmpeg-sources.json\n\n"
    )
    (out / "FFmpeg.txt").write_bytes(notice.encode() + license_text)


def pack_sources():
    """Keep FFmpeg source downloads separate from the playable ZIPs."""
    manifest = Path("build/ffmpeg/macos/licenses/SOURCES.txt")
    sources = {}
    for line in manifest.read_text().splitlines():
        digest, url = line.split()
        sources["macos/" + url.split("/")[-1]] = (url, digest)
    for platform, (*_, revision, digest) in builds.items():
        url = f"https://codeload.github.com/FFmpeg/FFmpeg/tar.gz/{revision}"
        sources[f"{platform}/ffmpeg-{revision}.tar.gz"] = (url, digest)
    sources["linux/ffmpeg-builds.tar.gz"] = (
        "https://codeload.github.com/FFmpeg-Builds/FFmpeg-Builds/tar.gz/6c9aec5fc9a72ec3abedd1fa84db141fa18cf52b",
        "81da4f7c878dc0f60e6b8d0049a112e32178e20f025d468fe4e99e77b2dfe0ec",
    )
    with tarfile.open("dist/ffmpeg-sources.tar", "w") as archive:
        for name, (url, digest) in sources.items():
            data = verified(url, digest)
            entry = tarfile.TarInfo(name)
            entry.size = len(data)
            archive.addfile(entry, io.BytesIO(data))
        archive.add(manifest, "macos/SOURCES.txt")
        archive.add("packaging/macos/ffmpeg.sh", "macos/ffmpeg.sh")
        archive.add("packaging/ffmpeg.py", "ffmpeg.py")
        for platform in builds:
            archive.add(f"build/{platform}/libexec/FFmpeg.txt", f"{platform}/FFmpeg.txt")


if __name__ == "__main__":
    if sys.argv[1] == "sources":
        pack_sources()
    else:
        install(sys.argv[1])
