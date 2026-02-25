@echo off
setlocal enabledelayedexpansion

set FUNCTION_NAME=removeDuplicateEmails
set ENV_FILE=.env
set VARS=

for /f "usebackq tokens=1,2 delims==" %%A in ("%ENV_FILE%") do (
    if not "%%A"=="" if not "%%A"=="#*" (
        set "KEY=%%A"
        set "VALUE=%%B"

        if defined VARS (
            set "VARS=!VARS!,!KEY!=!VALUE!"
        ) else (
            set "VARS=!KEY!=!VALUE!"
        )
    )
)

echo Updating environment variables:
echo !VARS!
echo.

aws lambda update-function-configuration --function-name %FUNCTION_NAME% --environment "Variables={!VARS!}"

echo.
echo Lambda environment variables updated.
pause
