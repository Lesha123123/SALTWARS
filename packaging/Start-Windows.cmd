@echo off
setlocal DisableDelayedExpansion
if not exist "%~dp0Windows\SALTWARS.exe" goto missing
"%~dp0Windows\SALTWARS.exe" %*
set "result=%errorlevel%"
if not "%result%"=="0" pause
exit /b %result%
:missing
echo Extract the entire archive first. Windows\SALTWARS.exe was not found.
pause
exit /b 1
