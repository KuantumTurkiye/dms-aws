@echo off
REM Lambda Deploy + Environment Update Script

REM Running with powershell ExecutionPolicy bypass
echo ===============================
echo [1/2] Updating Environment variables...
echo ===============================

powershell -ExecutionPolicy Bypass -File "%~dp0update_env.ps1"
IF ERRORLEVEL 1 (
    echo Environment update FAILED!
    pause
    exit /b 1
)

echo ===============================
echo [2/2] Updating Lambda code...
echo ===============================

powershell -ExecutionPolicy Bypass -File "%~dp0update_code.ps1"
IF ERRORLEVEL 1 (
    echo Code update FAILED!
    pause
    exit /b 1
)

echo ===============================
echo Deployment completed successfully!
echo ===============================
pause
