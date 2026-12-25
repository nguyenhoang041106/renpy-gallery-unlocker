"""Click through the real page in a real browser, with a game the real engine made.

python3 tools/check_window.py FOLDER_FOR_PICTURES
Needs Linux, Go, xvfb, and Ubuntu's renpy and webkit2gtk-driver packages.
"""
import base64, json, os, pathlib, shutil, subprocess, sys, tempfile, time, urllib.request

root = pathlib.Path(__file__).resolve().parent.parent
shots = pathlib.Path(sys.argv[1]); shots.mkdir(parents=True, exist_ok=True)
top = pathlib.Path(tempfile.mkdtemp())
home, game = top / "home", top / "home" / "Games" / "HarbourDay-1.0-pc"
failed = 0


def ok(name, good, extra=""):
    global failed
    failed += not good
    print("ok  " if good else "FAIL", name, "" if good else extra)


def engine(mode=""):
    out = top / "probe.json"
    probe = game / "game" / "zz_probe.rpy"
    shutil.copy(root / "tools/probe.rpy", probe)
    env = {**os.environ, "HOME": str(home), "SDL_AUDIODRIVER": "dummy", "PROBE_OUT": str(out), "PROBE_MODE": mode}
    subprocess.run(["timeout", "60", "xvfb-run", "-a", "/usr/bin/python3.12", "-s", "/usr/games/renpy", str(game), "run"], env=env, capture_output=True)
    probe.unlink()
    a = json.loads(out.read_text())
    return sum(map(sum, a["images"].values())) + sum(a["replays"].values()), a["coins"]


(game / "game").mkdir(parents=True)
for f in (root / "testdata/compiled").glob("*.rpyc"):
    shutil.copy(f, game / "game")
shutil.copytree(root / "testgame/game/images", game / "game/images")
# The second game keeps its own marks. Its progress file is in the game folder.
train = top / "home" / "Games" / "NightTrain-1.0-pc"
(train / "game").mkdir(parents=True)
for f in (root / "testdata/own-8.1.3").glob("*.rpyc"):
    shutil.copy(f, train / "game")
ok("one picture open at first", engine("play") == (1, 7))

subprocess.run(["go", "build", "-o", top / "app", "."], cwd=root, check=True)
app = subprocess.Popen([top / "app", "-no-window", "-port=8765"], env={**os.environ, "HOME": str(home), "XDG_CONFIG_HOME": str(home / ".config")}, stdout=subprocess.DEVNULL)
driver = subprocess.Popen(["xvfb-run", "-a", "-s", "-screen 0 1280x1024x24", "WebKitWebDriver", "--port=8766"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def wd(method, path, body=None):
    r = urllib.request.Request("http://127.0.0.1:8766" + path, method=method, data=None if body is None else json.dumps(body).encode())
    return json.load(urllib.request.build_opener(urllib.request.ProxyHandler({})).open(r, timeout=30))["value"]


try:
    for _ in range(50):
        try:
            wd("GET", "/status"); break
        except OSError:
            time.sleep(0.2)
    browser = "/usr/lib/x86_64-linux-gnu/webkit2gtk-4.1/MiniBrowser"
    s = "/session/" + wd("POST", "/session", {"capabilities": {"alwaysMatch": {"webkitgtk:browserOptions": {"binary": browser, "args": ["--automation"]}}}})["sessionId"]
    js = lambda code: wd("POST", s + "/execute/sync", {"script": code, "args": []})
    text = lambda i: js(f"return document.getElementById('{i}').innerText")
    shown = lambda i: js(f"return document.getElementById('{i}').checkVisibility()")

    def click(css, words=""):
        for e in wd("POST", s + "/elements", {"using": "css selector", "value": css}):
            e = next(iter(e.values()))
            if words in wd("GET", f"{s}/element/{e}/text"):
                wd("POST", f"{s}/element/{e}/click", {})
                time.sleep(0.6)
                return
        ok(f"found {css} {words}", False)

    def shot(name):
        (shots / f"{name}.png").write_bytes(base64.b64decode(wd("GET", s + "/screenshot")))

    wd("POST", s + "/window/rect", {"width": 820, "height": 760})
    wd("POST", s + "/url", {"url": "http://127.0.0.1:8765/"}); time.sleep(1)
    ok("the game is found", "HarbourDay-1.0-pc" in text("games"), text("games")); shot("1-games")
    click("#by-path button"); ok("empty folder explained", "Ren'Py game" in text("error"), text("error"))
    click("#browse"); ok("browser starts", str(home) in text("folders") or "/" in text("folders"), text("folders"))
    click("#games button", "HarbourDay")
    ok("old message is gone", not shown("error"))
    ok("counts", "5 pictures, 4 locked" in text("picture-count") and "2 scenes, 2 locked" in text("scene-count"), text("picture-count")); shot("2-before")
    ok("nothing to undo", js("return document.getElementById('undo').disabled"))
    click("#unlock"); ok("unlocked", "4 pictures and 2 scenes" in text("done"), text("done") + text("error")); shot("3-unlocked")
    ok("all open", "all open" in text("picture-count") and js("return document.getElementById('unlock').disabled"))
    ok("everything open in the game", engine("play-boat") == (7, 9))
    click("#back"); click("#games button", "HarbourDay")
    ok("sees later progress", shown("undo-hint") and shown("full") and not js("return document.getElementById('full').disabled")); shot("4-played-since")
    click("#undo"); ok("undone", "Undone" in text("done"), text("error"))
    ok("locked again in the game, progress kept", engine() == (1, 9))
    ok("no card for marks", not shown("lock-card"))
    click("#names summary"); ok("names shown", "cg boat" in text("names"))
    click("#back"); click("#games button", "NightTrain")
    ok("asks to start the game once", "Start it once" in text("problem") and "8 marks" in text("lock-count"), text("problem") + text("lock-count"))
    keys = (home / ".renpy/tokens/security_keys.txt").read_bytes()
    (home / ".renpy/tokens/security_keys.txt").write_bytes(keys + (root / "testdata/own-8.1.3/tokens/security_keys.txt").read_bytes())
    saves = home / ".renpy/nighttrain-test-1700000001"; saves.mkdir()
    shutil.copy(root / "testdata/own-8.1.3/persistent", saves)
    click("#back"); click("#games button", "NightTrain")
    ok("counts marks", "8 marks, 8 locked" in text("lock-count"), text("lock-count")); shot("6-marks")
    click("#scenes"); click("#unlock")
    ok("only marks opened", "Unlocked 8 marks" in text("done") and "2 locked" in text("scene-count"), text("done") + text("error"))
    click("#undo"); ok("marks locked again", "8 locked" in text("lock-count"), text("lock-count"))
    (home / ".renpy/tokens/security_keys.txt").write_bytes(keys)
    click("#back"); click("#games button", "HarbourDay")
    # The program is open: nothing may change.
    fake = game / "HarbourDay"; shutil.copy("/usr/bin/sleep", fake); p = subprocess.Popen([fake, "60"])
    click("#unlock"); ok("asks to close the game", "HarbourDay" in text("error") and "Close it first" in text("error"), text("error")); shot("5-open")
    p.kill(); p.wait()
    wd("POST", s + "/window/rect", {"width": 420, "height": 760}); time.sleep(0.3)
    ok("fits a narrow window", js("return document.documentElement.scrollWidth <= innerWidth"))
    wd("DELETE", s)
finally:
    app.kill(); driver.terminate()
print("failed:", failed)
sys.exit(failed > 0)
