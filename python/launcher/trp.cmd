@echo off
setlocal EnableExtensions

set "TRP_APP=%~dp0trp.pyzw"
set "TRP_PY="

if defined TRP_PYTHON (
    set "TRP_PY=%TRP_PYTHON:"=%"
    goto :run_exe
)

if exist "%~dp0runtime\python.exe" (
    set "TRP_PY=%~dp0runtime\python.exe"
    goto :run_exe
)

for /f "delims=" %%I in ('where python.exe 2^>nul ^| findstr /I /V "\\WindowsApps\\"') do (
    set "TRP_PY=%%I"
    goto :run_exe
)

where py.exe >nul 2>nul
if not errorlevel 1 (
    py -3 "%TRP_APP%" %*
    exit /b %ERRORLEVEL%
)

python "%TRP_APP%" %*
exit /b %ERRORLEVEL%

:run_exe
"%TRP_PY%" "%TRP_APP%" %*
exit /b %ERRORLEVEL%
