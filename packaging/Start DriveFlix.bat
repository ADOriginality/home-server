@echo off
REM Starts DriveFlix from this folder and opens it in your browser.
cd /d "%~dp0"
start "" "%~dp0DriveFlix.exe"
timeout /t 2 /nobreak >nul
start "" "http://127.0.0.1:8484/"
