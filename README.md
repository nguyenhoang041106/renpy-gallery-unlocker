# Ren'Py Gallery Unlocker

A small Windows program that opens the picture gallery and the replay scenes
of a Ren'Py game on your own PC, and can lock them again.

Version 0.9. It has been tried on GitHub's Windows test computers and with
made-up games in the real Ren'Py engine. It has not been used on a normal
Windows PC or with a published game yet.

## How to use it

1. Start the game once if it is new, then close it.
2. Start `RenPyGalleryUnlocker.exe`. Windows may warn that it does not know
   the program, because it is not signed. A small window opens.
3. Choose the game from the list, or paste its folder. That is the folder with
   another folder named `game` in it.
4. Press Unlock, then start the game and look at its gallery.
5. Press Undo to lock everything again.

If no window opens, start `RenPyGalleryUnlocker-messages.exe` instead. It shows
an address to open in your browser.

## What it changes

Ren'Py keeps what you have seen in a file named `persistent`. This program
changes only that file. It adds no files to the game, and does not touch the
game's own files or your saved games. The window has up to three boxes:

- **Gallery pictures** and **Replay scenes**: names in Ren'Py's own list of what
  you have seen.
- **The game's own marks**: notes that the game keeps itself, such as
  `persistent.saw_beach = True`. The story may look at these too and may then
  change a little. Leave the box empty if you do not want that.

Before each change it copies the file to
`%APPDATA%\RenPyGalleryUnlocker\backups`. "Open backup folder" shows the copies.
They are never deleted by the program.

Undo puts the old file back, byte for byte. If you have played since the unlock,
it keeps your new progress and takes back only what it opened. A picture you
found yourself after the unlock is locked again too, because the file does not
say how it was opened. "Put back the full old file" goes back completely.

## Which games work

Works:

- Games that use Ren'Py's own gallery (`Gallery`) and scene list (`Replay`).
- Games with a gallery of their own that looks at marks which the story sets:
  switches that are on or off, and names in a list, a set or a dict.
- Packed in Ren'Py's own `.rpa` files or not packed.
- Tested with Ren'Py 8.1.3 and 8.3.4. Ren'Py 7 keeps the same kind of file, but
  it could not be tried, so do not count on it.

Left alone on purpose, and named in the window:

- Marks that look like a paid extra, a code or an age check. The program goes by
  their names and by how the script sets them. When in doubt it does not open
  them, so now and then it leaves out a harmless one.

Does not work:

- Marks that count something ("play three times"), or that get their name or
  value while the game runs. The window names the ones it can see.
- Galleries that keep their marks in another kind of file, or in a saved game.
- A gallery button that is hidden in the main menu by a rule of another kind.
- Games that pack or scramble their files in a way of their own.
- Games that work out the name of their save folder while they run.
- Games signed with the newest kind of Ren'Py signature, which was not in a
  finished Ren'Py version when this was written.

It only opens what is already in the game's files. It does not add missing
pictures, and it does not touch payment, licence or copy protection checks.

If a game uses Steam Cloud, Steam may put an older progress file back.

## For developers

Go 1.27, no other packages.

    go test ./...                              all quick tests
    go test -fuzz FuzzReaders -fuzzminimizetime 10x .   damaged files
    ENGINE=1 go test -run Engine .             with the real Ren'Py engine (Linux)
    python3 tools/check_window.py PICTURES     clicks through the page (Linux)
    python3 tools/pack.py OUTPUT.zip           builds the Windows zip
    python3 tools/try_program.py PROGRAM       tries the finished program

`testgame` and `testgame-own` are small made-up games for the tests: one with
Ren'Py's gallery, one with marks of its own. `testdata` holds the same games
compiled, and what the engine saved for them. The signing keys there were made
only for these tests.

| File | What it does |
| --- | --- |
| `scan.go`, `code.go`, `archive.go` | read the game's scripts |
| `locks.go` | finds the marks that a game keeps itself |
| `pickle.go`, `persist.go` | read and change the progress file, without running anything in it |
| `unlock.go` | copies, unlocks and undoes |
| `server.go`, `web/` | the window |
