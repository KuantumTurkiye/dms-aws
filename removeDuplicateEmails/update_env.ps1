$FunctionName = "removeDuplicateEmails"

$EnvFile = ".env"

$vars = @{}
Get-Content $EnvFile | ForEach-Object {
    $_ = $_.Trim()
    if (-not [string]::IsNullOrWhiteSpace($_) -and -not $_.StartsWith("#")) {
        $parts = $_ -split "=", 2
        if ($parts.Count -eq 2) {
            $key = $parts[0].Trim()
            $value = $parts[1].Trim()
            $vars[$key] = $value
        }
    }
}

$varString = ($vars.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" }) -join ","

Write-Host "Updating environment variables:"
Write-Host $varString
Write-Host ""

aws lambda update-function-configuration --function-name $FunctionName --environment "Variables={$varString}"

Write-Host ""
Write-Host "Lambda environment variables updated."
