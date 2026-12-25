# Added to a copy of the second test game by the engine tests, never to a real
# game. It draws the album screen and writes down which lines it shows.
# Ubuntu runs Ren'Py 8.3.4 with a Python that is too new for it.
python early:
    import ast
    if not hasattr(ast, "Num"):
        ast.Num = lambda n: ast.Constant(n)
        ast.Str = lambda s: ast.Constant(s)
        ast.NameConstant = lambda value: ast.Constant(value)

init 1950 python:
    import os, json

    def _probe():
        if os.environ.get("PROBE_MODE") == "play":
            persistent.trips = 3
        renpy.show_screen("album")
        renpy.restart_interaction()
        renpy.ui.pausebehavior(0.1)
        renpy.ui.interact()
        shown = []
        def look(d):
            if isinstance(d, renpy.text.text.Text):
                shown.append("".join(i for i in d.text if isinstance(i, str)))
        renpy.get_screen("album").visit_all(look)
        with open(os.environ["PROBE_OUT"], "w") as f:
            json.dump({
                "shown": shown,
                "replays": {l: r.get_sensitive() for l, r in (
                    ("station", Replay("station", locked=not persistent.saw_station)),
                    ("tunnel", Replay("tunnel", locked=not persistent.saw_tunnel)))},
                "trips": persistent.trips, "vault": persistent.vault, "supporter": persistent.supporter, "extra": persistent.extra_page,
                "album": list(persistent.album), "version": renpy.version_only,
            }, f)
        renpy.save_persistent()
        renpy.quit()

label main_menu:
    $ _probe() if "PROBE_OUT" in os.environ else None
    return
