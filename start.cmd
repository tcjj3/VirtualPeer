@echo off
cd /d "%~dp0"
VirtualPeer.exe -tcp 8000,10810 -firewall
if errorlevel 1 pause
