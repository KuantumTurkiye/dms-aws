@echo off
setlocal

REM ==========================
REM Lambda Deploy Script (BAT)
REM ==========================

set "FunctionName=sendCard"
set "Region=eu-central-1"

echo === Lambda Deploy Script Has Started ===

REM Get AWS Account ID and Role ARN
for /f "delims=" %%i in ('aws sts get-caller-identity --query Account --output text') do set "AccountId=%%i"
if "%AccountId%"=="" (
    echo Could not retrieve AWS Account ID!
    pause
    exit /b 1
)

for /f "delims=" %%i in ('aws lambda get-function-configuration --function-name %FunctionName% --query Role --output text 2^>nul') do set "RoleArn=%%i"
if "%RoleArn%"=="" (
    echo Could not retrieve Role ARN!
    pause
    exit /b 1
)

REM Extract Role Name from ARN
set "RoleName=%RoleArn:arn:aws:iam::=%"
for /f "tokens=2 delims=:" %%a in ("%RoleName%") do set "RoleName=%%a"
set "RoleName=%RoleName:role/=%"

if "%RoleName%"=="" (
    echo Could not extract Role Name!
    pause
    exit /b 1
)

echo AWS Account: %AccountId%
echo Role ARN: %RoleArn%

REM 1. Go Build
echo [1/3] Go build is starting...
set GOOS=linux
set GOARCH=amd64

if exist bootstrap del /f /q bootstrap
go build -o bootstrap main.go
if errorlevel 1 (
    echo Go build failed!
    pause
    exit /b 1
)
echo Go build completed successfully.

REM 2. ZIP
echo [2/3] function.zip is being created...
if exist function.zip del /f /q function.zip

powershell -Command "Compress-Archive -Path 'bootstrap','service-account.json','idcard.png','Roboto-Regular.ttf','ArialNarrow.ttf' -DestinationPath 'function.zip' -Force"

if not exist function.zip (
    echo ZIP creation failed!
    pause
    exit /b 1
)
echo function.zip created successfully.

REM 3. Lambda Deploy
echo [3/3] Checking Lambda function status: %FunctionName% in %Region%...
aws lambda get-function --function-name %FunctionName% --region %Region% >nul 2>nul
if errorlevel 1 (
    echo Function not found, creating new Lambda function...
    aws lambda create-function ^
        --function-name %FunctionName% ^
        --runtime go1.x ^
        --role %RoleArn% ^
        --handler bootstrap ^
        --zip-file fileb://function.zip ^
        --region %Region%
    if errorlevel 1 (
        echo Lambda function could not be created!
        pause
        exit /b 1
    )
    echo Lambda function created successfully: %FunctionName%
) else (
    echo Function exists, updating code for: %FunctionName%...
    aws lambda update-function-code ^
        --function-name %FunctionName% ^
        --zip-file fileb://function.zip ^
        --region %Region% --publish
    if errorlevel 1 (
        echo Lambda function code could not be updated!
        pause
        exit /b 1
    )
    echo Lambda function code updated successfully: %FunctionName%
)

echo === Deployment completed successfully! ===
pause
