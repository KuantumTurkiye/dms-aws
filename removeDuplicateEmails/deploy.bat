@echo off
set GOOS=linux
set GOARCH=amd64

go build -o bootstrap main.go
IF ERRORLEVEL 1 (
    echo Go build failed.
    exit /b 1
)

IF EXIST function.zip DEL function.zip

powershell -Command "Compress-Archive -Path @('bootstrap', 'service-account.json') -DestinationPath 'function.zip' -Force"

aws lambda update-function-code --function-name removeDuplicateEmails --zip-file fileb://function.zip --region eu-central-1