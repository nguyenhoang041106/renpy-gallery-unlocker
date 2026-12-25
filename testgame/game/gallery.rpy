# The gallery and the scene list use Ren'Py's own Gallery and Replay features.

init python:
    g = Gallery()
    g.locked_button = Solid("#777")

    g.button("sunrise")
    g.unlock_image("cg sunrise")

    g.button("boat")
    g.unlock_image("cg boat")

    # Two pictures on one button, each with its own lock.
    g.button("lighthouse")
    g.unlock_image("cg lighthouse day")
    g.unlock_image("cg lighthouse night")

    # The lock names a different picture than the one it shows.
    g.button("crab")
    g.image("cg crab")
    g.unlock("cg crab")

screen gallery():
    tag menu
    add Solid("#26343b")
    text "Gallery" xalign 0.5 ypos 14 size 24
    grid 2 2:
        align (0.5, 0.5)
        spacing 14
        add g.make_button("sunrise", Transform("cg sunrise", zoom=0.3))
        add g.make_button("boat", Transform("cg boat", zoom=0.3))
        add g.make_button("lighthouse", Transform("cg lighthouse day", zoom=0.3))
        add g.make_button("crab", Transform("cg crab", zoom=0.3))
    textbutton "Back" action Return() align (0.02, 0.98)

screen scenes():
    tag menu
    add Solid("#26343b")
    vbox:
        align (0.5, 0.5)
        spacing 10
        text "Scenes" size 24
        textbutton "The lighthouse" action Replay("lighthouse") text_insensitive_color "#777" text_idle_color "#fff"
        textbutton "The beach" action Replay("beach", scope={"visits": 1}) text_insensitive_color "#777" text_idle_color "#fff"
    textbutton "Back" action Return() align (0.02, 0.98)

screen main_menu():
    tag menu
    add "bg harbour"
    vbox:
        align (0.5, 0.5)
        spacing 8
        text "A Day at the Harbour" color "#123" size 28
        textbutton "Start" action Start() text_color "#123"
        textbutton "Gallery" action ShowMenu("gallery") text_color "#123"
        textbutton "Scenes" action ShowMenu("scenes") text_color "#123"
        textbutton "Quit" action Quit(confirm=False) text_color "#123"
