param (
    [string]$FunctionName = "sendCard",
    [string]$Region = "eu-central-1"
)

Write-Host "=== Lambda Deploy Script Has Started ==="

# 0. Extract AWS Account ID, Role ARN, and Role Name
$AccountId = (aws sts get-caller-identity --query Account --output text)
if (-not $AccountId) {
    Write-Host "Could not retrieve AWS Account ID!" -ForegroundColor Red
    exit 1
}

$RoleArn = (aws lambda get-function-configuration --function-name $FunctionName --query 'Role' --output text 2>$null)
if (-not $RoleArn) {
    Write-Host "Could not retrieve Role ARN!" -ForegroundColor Red
    exit 1
}

$RoleName = $RoleArn -replace "arn:aws:iam::\d+:role/", ""
if (-not $RoleName) {
    Write-Host "Could not retrieve Role Name!" -ForegroundColor Red
    exit 1
}

Write-Host "AWS Account: $AccountId"
Write-Host "Role ARN: $RoleArn"

# 1. Go Build
Write-Host "[1/3] Go build initiated..."
$env:GOOS = "linux"
$env:GOARCH = "amd64"

if (Test-Path bootstrap) { Remove-Item bootstrap }
go build -o bootstrap main.go
if ($LASTEXITCODE -ne 0) {
    Write-Host "Go build failed!" -ForegroundColor Red
    exit 1
}
Write-Host "Go build completed."

# 2. ZIP
Write-Host "[2/3] Creating function.zip..."
if (Test-Path function.zip) { Remove-Item function.zip }

Compress-Archive -Path @(
    'bootstrap',
    'service-account.json',
    'idcard.png',
    'Roboto-Regular.ttf',
    'ArialNarrow.ttf'
) -DestinationPath 'function.zip' -Force

Write-Host "function.zip is ready."

# 3. Lambda check & deploy
Write-Host "[3/3] Checking Lambda function status: $FunctionName"
aws lambda get-function --function-name $FunctionName --region $Region 2>$null
$exists = ($LASTEXITCODE -eq 0)

if (-not $exists) {
    Write-Host "Function not found, creating new Lambda function..." -ForegroundColor Yellow

    aws lambda create-function `
        --function-name $FunctionName `
        --runtime go1.x `
        --role $RoleArn `
        --handler bootstrap `
        --zip-file fileb://function.zip `
        --region $Region

    if ($LASTEXITCODE -eq 0) {
        Write-Host "Lambda function created successfully: $FunctionName" -ForegroundColor Green
    } else {
        Write-Host "Lambda function could not be created!" -ForegroundColor Red
        exit 1
    }
} else {
    Write-Host "Function exists, updating code for: $FunctionName" -ForegroundColor Cyan

    aws lambda update-function-code `
        --function-name $FunctionName `
        --zip-file fileb://function.zip `
        --region $Region --publish

    if ($LASTEXITCODE -eq 0) {
        Write-Host "Lambda function code updated successfully: $FunctionName" -ForegroundColor Green
    } else {
        Write-Host "Lambda function code could not be updated!" -ForegroundColor Red
        exit 1
    }
}

Write-Host "=== Deployment completed successfully! ==="
pause
