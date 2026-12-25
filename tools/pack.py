"""Build for Windows and make the zip: python tools/pack.py OUTPUT.zip (needs Go)."""
import os, pathlib, subprocess, sys, zipfile

root = pathlib.Path(__file__).resolve().parent.parent
top = "RenPyGalleryUnlocker/"
# The second program is the same one with a window that shows messages.
programs = {"RenPyGalleryUnlocker.exe": "-s -w -H windowsgui", "RenPyGalleryUnlocker-messages.exe": "-s -w"}
for name, flags in programs.items():
    subprocess.run(["go", "build", "-trimpath", "-ldflags", flags, "-o", root / "dist" / name, "."], cwd=root,
                   env={**os.environ, "GOOS": "windows", "GOARCH": "amd64", "CGO_ENABLED": "0"}, check=True)
with zipfile.ZipFile(sys.argv[1], "w", zipfile.ZIP_DEFLATED) as z:
    for name in programs:
        z.write(root / "dist" / name, top + name)
    for source, name in (("README.md", "README.txt"), ("THIRD-PARTY-LICENSES.txt",) * 2):
        z.writestr(top + name, (root / source).read_text(encoding="utf-8").replace("\n", "\r\n"))
