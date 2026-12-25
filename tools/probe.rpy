# Added to a copy of the test game by the engine tests, never to a real game.
# It asks the running engine what is locked and writes the answer to a file.
# Ubuntu runs Ren'Py 8.3.4 with a Python that is too new for it.
python early:
    import ast
    if not hasattr(ast, "Num"):
        ast.Num = lambda n: ast.Constant(n)
        ast.Str = lambda s: ast.Constant(s)
        ast.NameConstant = lambda value: ast.Constant(value)

init 1950 python:
    import os, json

    def _probe_state():
        return {
            "buttons": {str(k): b.check_unlock() for k, b in g.buttons.items()},
            "images": {str(k): [i.check_unlock(True) for i in b.images] for k, b in g.buttons.items()},
            "replays": {l: Replay(l).get_sensitive() for l in ("lighthouse", "beach")},
            "coins": persistent.coins,
            "version": renpy.version_only,
        }

    def _probe():
        mode = os.environ.get("PROBE_MODE", "")
        if mode == "play":
            # What a player who took the sunrise path has seen.
            renpy.show("cg sunrise")
            persistent.coins = 7
        if mode == "play-boat":
            renpy.show("cg boat")
            persistent.coins = 9
        with open(os.environ["PROBE_OUT"], "w") as f:
            json.dump(_probe_state(), f)
        renpy.save_persistent()
        renpy.quit()

label main_menu:
    $ _probe() if "PROBE_OUT" in os.environ else None
    $ shot = os.environ.get("PROBE_SHOW")
    if shot:
        call screen expression shot
    return
