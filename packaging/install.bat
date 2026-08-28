@echo off
rem SPDX-License-Identifier: MPL-2.0
rem
rem ContextEXIF - install
rem
rem This is a convenience wrapper, nothing more: every line of the actual
rem install lives in contextexif.exe, which does the same work when you run
rem "contextexif.exe -install" yourself or answer Yes to the question it asks
rem the first time you open it. The file exists so that installing does not
rem require opening a command prompt.
rem
rem It will:
rem   - copy the app to %%LOCALAPPDATA%%\Programs\ContextEXIF
rem   - add "Copy image metadata" to the right-click menu for .jpg and .jpeg
rem   - add a ContextEXIF folder to the Start menu
rem   - list ContextEXIF in Settings > Apps > Installed apps
rem
rem Nothing is written outside your own user account, so no administrator
rem rights are needed. Once it has run you can delete this folder.
rem
rem "start" hands the app off and lets this console window close straight
rem away; the app reports what happened in a message box of its own.

start "" "%~dp0contextexif.exe" -install
