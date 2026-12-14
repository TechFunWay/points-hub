@echo off
chcp 65001 > nul
cd /d "%~dp0"
if not exist "points-hub.exe" (echo 找不到 points-hub.exe，请先把它与本脚本放在同一目录 & pause & exit /b 1)
if exist "points-hub.config.json" ("points-hub.exe" start --open) else ("points-hub.exe" setup)
pause
