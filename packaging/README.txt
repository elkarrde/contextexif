ContextEXIF
===========

Right-click a photograph, get its film metadata on the clipboard.

ContextEXIF reads the camera, film, developer, lens, scanner and location
details recorded in a JPEG and formats them as a short block of emoji-labelled
lines, ready to paste into a caption:

    Kodak Portra 400 . 35mm
    Pentax MX
    SMC Pentax-M 50mm f/1.7
    1/125 . f/8 . 400
    Rodinal 1+50 . 20C . 11 min
    Plustek OpticFilm 8200i
    (c) Your Name

Nothing is ever written back to the photograph.


Installing
----------

If you downloaded this as a .zip, unblock it first: right-click the .zip,
choose Properties, tick Unblock at the bottom, click OK - and only then
extract it.

Windows marks every file that came from the internet, and passes the mark
on to whatever you extract from a marked .zip. ContextEXIF is not signed by
a certificate authority - that costs money it does not have - so on a marked
copy Windows shows a blue "Windows protected your PC" screen and hides the
Run anyway button behind a "More info" link. Unblocking the .zip clears the
mark before it spreads, and nothing warns you about anything.

If you have already extracted it, do the same on contextexif.exe itself.

Then double-click install.bat.

That copies the app into your own user folder, adds "Copy image metadata" to
the right-click menu for .jpg and .jpeg files, and puts ContextEXIF in the
Start menu and in Settings > Apps. It needs no administrator rights and
touches nothing outside your user account.

If you would rather not run a .bat file, double-click contextexif.exe instead:
the first time it opens it asks whether to add the right-click entry, and then
lets you choose a photograph.

Once it is installed you can delete this folder.


Using it
--------

Right-click any JPEG in Explorer and choose "Copy image metadata".

A small window opens with one line per section. The block is already on your
clipboard - if the default is what you wanted, press Esc and paste.

Otherwise:
  - untick a line to leave it out (the clipboard updates as you do)
  - edit any line to correct or add to it
  - "Show unset" reveals the sections this photograph had nothing for, so you
    can type in a lab or a place name that was never recorded
  - "Copy" copies the current, edited selection
  - "Settings" opens the configuration file, which controls the sections,
    their emoji, their order and the name on the copyright line

Hover any line to see which section it is.

ContextEXIF shows what is in the photograph and lets you edit it before
copying. It never decides what the photograph meant: when a Minolta or Sony
body records a lens number that fits several lenses, the lens line is left
out rather than guessed.

The "iso3200.net..." button connects your lens and camera collection on
iso3200.net: make a key on the key page it opens, paste it in, and press
Log in. Then, when a camera or lens someone wrote isn't in your collection,
a note says so under that line, naming the closest one you do have (a scan
tagged Pentax MV1 when your camera is an MV). The note is never copied. To
correct the file itself, use Roll Data Manager. The copyright line also
takes your name from your iso3200.net profile, unless the settings file
names you. If you logged in before version 0.12.0, press Sync now once to
fetch your cameras and that name. That button (Log in, Sync now) is the
only thing that ever goes online; opening a photograph reads the copy kept
on your computer.

Uninstalling
------------

Any one of:
  - Start menu > ContextEXIF > Uninstall ContextEXIF
  - Settings > Apps > Installed apps > ContextEXIF > Uninstall
  - uninstall.bat, if you still have this folder

Your settings file is kept, in %APPDATA%\contextexif, in case you install
again (and so are any answers you gave version 0.10.0's lens questions).

If you logged in to iso3200.net, the uninstaller asks whether you will be
installing ContextEXIF again. Yes keeps your key, so the next install is
logged in straight away; No (the default) removes the key and the copy of
your lens collection. Installing a new version over the old one is not an
uninstall, and keeps everything without asking. Delete that folder by hand
if you want all of it gone.


About
-----

ContextEXIF is free software under the MPL-2.0 - see LICENSE.
Source, issues and newer versions: https://codeberg.org/elkarrde/contextexif

It reads the metadata written by ExifNotes, and the format iso3200's Roll
Data Manager is being built to write, and falls back to standard EXIF tags
for the fields a camera records itself.
