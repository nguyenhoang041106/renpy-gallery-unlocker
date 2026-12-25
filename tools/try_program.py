"""Try the finished program on the two made-up games: unlock, look, undo.

python tools/try_program.py PROGRAM             works on Windows and Linux
python tools/try_program.py PROGRAM --window    also opens its window in Edge and
    then CLOSES EVERY EDGE WINDOW, so this is only for a test computer
"""
import json, os, pathlib, shutil, subprocess, sys, tempfile, time, urllib.request

root = pathlib.Path(__file__).resolve().parent.parent
program = pathlib.Path(sys.argv[1]).resolve()
windows = os.name == "nt"
home = pathlib.Path(tempfile.mkdtemp()).resolve() / "Hoàng test"
saves = home / "AppData/Roaming/RenPy" if windows else home / ".renpy"
games = home / "Games"
failed = 0


def ok(name, good, extra=""):
    global failed
    failed += not good
    print("ok  " if good else "FAIL", name, "" if good else extra, flush=True)


def ask(port, path, body=None):
    r = urllib.request.Request(f"http://127.0.0.1:{port}/api/{path}", headers={"X-Unlocker": "1"},
                               data=None if body is None else json.dumps(body).encode())
    return json.load(urllib.request.build_opener(urllib.request.ProxyHandler({})).open(r, timeout=20))


def wait(port):
    for _ in range(80):
        try:
            return ask(port, "games")
        except OSError:
            time.sleep(0.25)
    sys.exit("the program did not start")


keys = b""
for name, scripts, progress in (("Harbour Day", "compiled", "saves/harbour-test-1700000000"), ("Night Train", "own-8.3.4", "own-8.3.4")):
    shutil.copytree(root / "testdata" / scripts, games / name / "game", ignore=shutil.ignore_patterns("persistent", "tokens"))
    folder = "harbour-test-1700000000" if "saves" in progress else "nighttrain-test-1700000001"
    (saves / folder).mkdir(parents=True)
    shutil.copy(root / "testdata" / progress / "persistent", saves / folder)
    tokens = root / "testdata" / ("saves" if "saves" in progress else scripts) / "tokens/security_keys.txt"
    keys += tokens.read_bytes()
(saves / "tokens").mkdir()
(saves / "tokens/security_keys.txt").write_bytes(keys)

env = {**os.environ, "HOME": str(home), "USERPROFILE": str(home), "APPDATA": str(home / "AppData/Roaming"), "XDG_CONFIG_HOME": str(home / ".config")}
env.pop("RENPY_PATH_TO_SAVES", None)
app = subprocess.Popen([program, "-no-window", "-port=8797"], env=env, stdout=subprocess.DEVNULL)
try:
    found = {pathlib.Path(g["Path"]).name: g["Path"] for g in wait(8797)["Games"]}
    ok("both games found", {"Harbour Day", "Night Train"} <= set(found), found)
    for name, want in (("Harbour Day", (4, 2, 0)), ("Night Train", (0, 2, 8))):
        count = lambda v: (v["LockedPictures"], v["LockedScenes"], v["LockedLocks"])
        files = {f: f.read_bytes() for f in saves.rglob("persistent")}
        v = ask(8797, "open", {"Path": found[name]})
        ok(f"{name}: locked at first", count(v) == want, v)
        v = ask(8797, "unlock", {"Path": found[name], "Pictures": True, "Scenes": True, "Locks": True})
        ok(f"{name}: open after the unlock", count(v) == (0, 0, 0) and v["CanUndo"], v)
        ok(f"{name}: only its own file changed", sum(f.read_bytes() != b for f, b in files.items()) == 1)
        v = ask(8797, "undo", {"Path": found[name]})
        ok(f"{name}: locked after undo", count(v) == want, v)
        ok(f"{name}: old file is back, byte for byte", all(f.read_bytes() == b for f, b in files.items()))
finally:
    app.kill()

if "--window" in sys.argv:
    app = subprocess.Popen([program, "-port=8798"])
    wait(8798)
    time.sleep(20)
    ok("runs while its window is open", app.poll() is None)
    subprocess.run(["taskkill", "/F", "/IM", "msedge.exe"], capture_output=True)
    try:
        app.wait(45)  # it would run for 5 minutes if no window had opened
        ok("stops after its window is closed", True)
    except subprocess.TimeoutExpired:
        ok("stops after its window is closed", False)
        app.kill()
print("failed:", failed)
sys.exit(failed > 0)
