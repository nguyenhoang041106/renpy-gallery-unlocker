# Writes compiled .rpyc files for the test game, in the engine's own format.
# Needed because the Ren'Py in Ubuntu is built so that it does not write them.
init 1900 python:
    import os, hashlib

    def _compile_all():
        s = renpy.game.script
        for fn, folder in list(s.script_files):
            if folder != renpy.config.gamedir or fn.startswith("zz_"):
                continue
            source = folder + "/" + fn + ".rpy"
            data, stmts = s.load_file(folder, fn + ".rpy")
            from renpy.compat.pickle import dumps
            with open(source + "c", "wb") as f:
                s.write_rpyc_header(f)
                s.write_rpyc_data(f, 1, dumps((data, stmts)))
                s.write_rpyc_data(f, 2, dumps((data, stmts)))
                with open(source, "rb") as src:
                    s.write_rpyc_md5(f, hashlib.md5(src.read()).digest())

    if "WRITE_RPYC" in os.environ:
        _compile_all()
        renpy.quit()
