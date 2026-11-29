# dmgbuild settings for the release DMG, run by scripts/macos-sign.sh with
# defines app, background and icon (the last two may be empty).
import os.path

app = defines["app"]
name = os.path.basename(app)

format = "UDZO"
filesystem = "HFS+"
files = [app]
symlinks = {"Applications": "/Applications"}
icon = defines.get("icon") or None
background = defines.get("background") or None

# the window matches the background image (660x400, with a @2x sibling)
window_rect = ((200, 120), (660, 400))
icon_size = 128
text_size = 13
default_view = "icon-view"
show_status_bar = False
show_toolbar = False
show_pathbar = False
show_sidebar = False
show_tab_view = False

# icons are placed by their centre
icon_locations = {name: (165, 200), "Applications": (495, 200)}
