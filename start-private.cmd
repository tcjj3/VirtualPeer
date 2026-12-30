@echo off
cd /d "%~dp0"
VirtualPeer.exe -tcp 8000,10810 -profile private
if errorlevel 1 pause
