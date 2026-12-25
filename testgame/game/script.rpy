# A small made-up game. The normal path shows one gallery picture and one scene;
# the rest stays locked until the player finds it.

image cg crab = "images/cg crab.png"

label start:
    scene bg harbour
    "Morning at the harbour. The first ferry is still tied up."
    menu:
        "Watch the sunrise":
            jump sunrise
        "Visit the lighthouse":
            jump lighthouse
        "Walk on the beach":
            jump beach

label sunrise:
    scene cg sunrise
    "The sun comes up behind the ferry."
    jump done

label lighthouse:
    scene cg lighthouse day
    "The keeper lets you climb to the top."
    scene cg lighthouse night
    "You stay until the lamp is lit."
    $ renpy.end_replay()
    jump done

label beach:
    scene cg crab
    "A crab waves at you."
    $ renpy.end_replay()
    scene cg boat
    "A small boat goes by."
    jump done

label done:
    "The end."
    return
