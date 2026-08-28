@echo off
rem SPDX-License-Identifier: MPL-2.0
rem
rem ContextEXIF - uninstall
rem
rem The same wrapper in reverse. It removes the right-click menu entry, the
rem Start-menu folder, the Settings > Apps entry, and the copy of the app in
rem %%LOCALAPPDATA%%\Programs\ContextEXIF.
rem
rem Your settings file is deliberately left where it is, so installing again
rem finds it waiting. Delete %%APPDATA%%\contextexif by hand if you want that
rem gone too.
rem
rem You do not need this file: the same uninstall is in the Start menu, and in
rem Settings > Apps > Installed apps > ContextEXIF > Uninstall. It is here for
rem anyone who still has the folder they unzipped and looks there first.

start "" "%~dp0contextexif.exe" -uninstall
