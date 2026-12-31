@echo off
cd /d "%~dp0"
if not exist virtualpeer.json copy /-Y virtualpeer.example.json virtualpeer.json >nul
VirtualPeer.exe -config virtualpeer.json
if errorlevel 1 pause
