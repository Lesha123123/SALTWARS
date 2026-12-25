@echo off
setlocal DisableDelayedExpansion
if not exist "%~dp0..\Windows\SALTWARS.exe" goto missing
pushd "%~dp0" || goto denied
"%~dp0..\Windows\SALTWARS.exe" --hardware-report
set "result=%errorlevel%"
popd
pause
exit /b %result%
:missing
echo Extract the entire archive first. Windows\SALTWARS.exe was not found.
pause
exit /b 1
:denied
echo Cannot open the diagnostics folder. Extract the archive to a writable folder.
pause
exit /b 1
