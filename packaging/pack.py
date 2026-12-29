"""Build release ZIPs on macOS, with UTF-8 filenames and Unix permissions."""

import os
import subprocess
import tempfile
import time
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo


def source_epoch():
    if "SOURCE_DATE_EPOCH" in os.environ:
        return int(os.environ["SOURCE_DATE_EPOCH"])
    commit = subprocess.run(
        ["git", "log", "-1", "--format=%ct"], capture_output=True, text=True
    )
    # Source archives may have no Git metadata.
    return int(commit.stdout.strip() or Path("Makefile").stat().st_mtime)


def pack(archive, root, paths, timestamp):
    with ZipFile(archive, "w") as out:
        for path in paths:
            entry = ZipInfo.from_file(path, str(path.relative_to(root)))
            entry.date_time = timestamp
            if entry.is_dir():
                out.writestr(entry, b"")
            else:
                out.writestr(entry, path.read_bytes(), compress_type=ZIP_DEFLATED)


epoch = source_epoch()
# ZIP stores dates starting in 1980, even when SOURCE_DATE_EPOCH is zero.
timestamp = max((1980, 1, 1, 0, 0, 0), time.gmtime(epoch)[:6])
with tempfile.TemporaryDirectory(dir="build") as directory:
    work = Path(directory)
    app = work / "Кнопка.app"
    subprocess.run(
        ["sh", "packaging/macos/build.sh", "build/knopka-macos"],
        env=dict(os.environ, APP_PATH=str(app), SOURCE_DATE_EPOCH=str(epoch)),
        check=True,
    )
    pack(work / "knopka-macos-arm64.zip", work, [app, *sorted(app.rglob("*"))], timestamp)
    for platform, executable, helper in (("windows", "Кнопка.exe", "ffmpeg.exe"), ("linux", "knopka", "ffmpeg")):
        root = Path("build") / platform
        paths = [root / executable, root / "libexec" / helper, root / "libexec/FFmpeg.txt"]
        pack(work / f"knopka-{platform}-x64.zip", root, paths, timestamp)

    dist = Path("dist")
    dist.mkdir(exist_ok=True)
    for archive in sorted(work.glob("*.zip")):
        print(archive.replace(dist / archive.name))
