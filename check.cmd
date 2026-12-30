@echo off
cd /d "%~dp0"
VirtualPeer.exe -test -firewall -trace
pause
