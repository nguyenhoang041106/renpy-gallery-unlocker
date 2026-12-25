# Ren'Py Gallery Unlocker

A small Windows program that opens the picture gallery and the replay scenes
of a Ren'Py game on your own PC, and can lock them again.

Version 0.2, an early version. It has been tried with Wine, a stand-in for
Windows, but not on a real Windows PC yet.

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

Ren'Py keeps a list of the pictures and scenes you have seen in a file named
`persistent`. This program adds names to that list and changes nothing else. It
adds no files to the game, and does not touch the game's own files or your
saved games.

Before each change it copies the file to
`%APPDATA%\RenPyGalleryUnlocker\backups`. "Open backup folder" shows the copies.
They are never deleted by the program.

Undo puts the old file back, byte for byte. If you have played since the unlock,
it keeps your new progress and takes out only the names it added. A picture you
found yourself after the unlock is locked again too, because the file does not
say how it was opened. "Put back the full old file" goes back completely.

## Which games work

Works:

- Games that use Ren'Py's own gallery (`Gallery`) and its own scene list
  (`Replay`), packed in Ren'Py's own `.rpa` files or not packed.

Does not work yet:

- Galleries that the game draws itself with its own switches, such as
  "finish the game once to open this". The program says so when it sees them.
- Games that pack their files in a way of their own. They are left alone.
- Games signed with the newest kind of Ren'Py signature, which is not in a
  finished Ren'Py version yet.
- Games that work out the name of their save folder while they run.

It only opens what is already in the game's files. It does not add missing
pictures, and it does not touch payment, licence or copy protection checks.

If a game uses Steam Cloud, Steam may put an older progress file back.

## For developers

Go 1.27, no other packages.

    go test ./...                              all quick tests
    ENGINE=1 go test -run Engine .             with the real Ren'Py engine (Linux)
    python3 tools/check_window.py PICTURES     clicks through the page (Linux)
    python3 tools/pack.py OUTPUT.zip           builds the Windows zip

`testgame` is a small made-up game for the tests. `testdata/compiled` holds the
same game compiled, and `testdata/saves` holds what the engine saved for it,
with a signing key made only for these tests.
