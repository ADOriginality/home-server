@echo off
REM Starts DriveFlix from this folder. DriveFlix opens your browser itself.
cd /d "%~dp0"
start "DriveFlix" "%~dp0DriveFlix.exe"
