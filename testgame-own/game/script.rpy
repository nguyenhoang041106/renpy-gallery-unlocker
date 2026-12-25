# A second made-up game. It keeps its own marks for what the player has found,
# in the ways that games commonly do, and does not use Ren'Py's Gallery.

default persistent.saw_station = False
default persistent.album = []
default persistent.postcards = {"north": False, "south": False}
default persistent.stamps = set()
default persistent.tunnel_closed = True
default persistent.big_text = False
default persistent.supporter = False
default persistent.vault = False
default persistent.trips = 0
default persistent.extra_page = False
define dlc_installed = False

label start:
    $ persistent.trips += 1
    "The night train leaves at ten."
    menu:
        "Look around the station":
            jump station
        "Get on the train":
            jump tunnel
        "Ask for the guard":
            jump guard

label station:
    $ persistent.saw_station = True
    $ persistent.postcards["north"] = True
    "The clock is five minutes slow."
    $ renpy.end_replay()
    return

label tunnel:
    $ persistent.saw_tunnel = True
    $ persistent.tunnel_closed = False
    $ persistent.album.append("tunnel")
    "It gets dark, and then light again."
    $ renpy.end_replay()
    $ persistent.album.append("bridge")
    $ persistent.stamps.add("river")
    $ persistent.postcards["south"] = True
    "The train crosses a bridge."
    return

label guard:
    $ word = renpy.input("What is the word?")
    if word.strip().lower() == "lantern":
        $ persistent.vault = True
    return

label extra:
    if dlc_installed:
        $ persistent.extra_page = True
    return

screen album():
    tag menu
    vbox:
        if persistent.saw_station:
            text "The station"
        else:
            text "?"
        if not persistent.tunnel_closed:
            text "The tunnel"
        for name in ["tunnel", "bridge"]:
            if name in persistent.album:
                text name
        if persistent.postcards["north"]:
            text "North"
        if persistent.postcards.get("south"):
            text "South"
        if "river" in persistent.stamps:
            text "River"
        if persistent.supporter:
            text "Thank you"
        if persistent.vault:
            text "The vault"
        if persistent.extra_page:
            text "The extra page"
        if persistent.trips >= 10:
            text "Ten trips"
        textbutton "Station again" action Replay("station", locked=not persistent.saw_station)
        textbutton "Tunnel again" action Replay("tunnel", locked=not persistent.saw_tunnel)
        textbutton "Bigger text" action ToggleField(persistent, "big_text")
        text "Night train" size (30 if persistent.big_text else 20)
        textbutton "Back" action Return()
