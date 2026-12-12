#Requires -Version 5.1
<#
.SYNOPSIS
    Demiurge (demi.exe) のビルドおよび任意の Windows サービス登録を行うスクリプト。
.DESCRIPTION
    Windows PowerShell 5.1 / PowerShell 7 (pwsh) 両対応。
    frontend/ の oxfmt・oxlint・Vite ビルドを実行した後、Go 単一バイナリ (demi.exe) をビルドします。
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1
    powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1 -SkipFrontend
    powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1 -InstallService -ConfigPath C:\demiurge\demi.yaml
#>
param(
    [string]$OutDir = ".",
    [string]$ConfigPath = "demi.yaml",
    [switch]$SkipFrontend,
    [switch]$SkipTests,
    [switch]$InstallService
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$OutDirAbs = [System.IO.Path]::GetFullPath((Join-Path $RepoRoot $OutDir))
if (-not (Test-Path $OutDirAbs)) {
    New-Item -ItemType Directory -Path $OutDirAbs | Out-Null
}
$ExePath = Join-Path $OutDirAbs "demi.exe"

function Invoke-Native {
    param(
        [string]$FilePath,
        [string[]]$Arguments,
        [string]$WorkDir
    )
    Push-Location $WorkDir
    $prevPref = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        & $FilePath @Arguments
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $prevPref
        Pop-Location
    }
    if ($code -ne 0) {
        throw "Command failed (exit $code): $FilePath $($Arguments -join ' ')"
    }
}

if (-not $SkipFrontend) {
    Write-Host "[1/4] フロントエンド依存解決・Lint・Format・Viteビルドを実行中..." -ForegroundColor Cyan
    $feDir = Join-Path $RepoRoot "frontend"
    Invoke-Native -FilePath "npm" -Arguments @("install", "--no-audit", "--no-fund") -WorkDir $feDir
    Invoke-Native -FilePath "npm" -Arguments @("run", "fmt:check") -WorkDir $feDir
    Invoke-Native -FilePath "npm" -Arguments @("run", "lint") -WorkDir $feDir
    Invoke-Native -FilePath "npm" -Arguments @("run", "build") -WorkDir $feDir
} else {
    Write-Host "[1/4] フロントエンドビルドをスキップ (同梱済み web/dist を使用)" -ForegroundColor Yellow
}

if (-not $SkipTests) {
    Write-Host "[2/4] Go 単体テストを実行中..." -ForegroundColor Cyan
    Invoke-Native -FilePath "go" -Arguments @("test", "./...") -WorkDir $RepoRoot
}

Write-Host "[3/4] demi.exe (Windows単一バイナリ) をビルド中..." -ForegroundColor Cyan
$env:CGO_ENABLED = "0"
Invoke-Native -FilePath "go" -Arguments @("build", "-trimpath", "-ldflags=-s -w", "-o", $ExePath, "./cmd/demi") -WorkDir $RepoRoot
Write-Host "ビルド完了: $ExePath" -ForegroundColor Green

$cfgAbs = [System.IO.Path]::GetFullPath((Join-Path $RepoRoot $ConfigPath))
if (-not (Test-Path $cfgAbs)) {
    $exampleCfg = Join-Path $RepoRoot "demi.yaml.example"
    if (Test-Path $exampleCfg) {
        Copy-Item $exampleCfg $cfgAbs
        Write-Host "設定テンプレートを作成しました: $cfgAbs" -ForegroundColor Yellow
    }
}

if ($InstallService) {
    Write-Host "[4/4] Windows サービス (Demiurge) を登録・起動中 (管理者権限が必要)..." -ForegroundColor Cyan
    Invoke-Native -FilePath $ExePath -Arguments @("-svc", "install", "-config", $cfgAbs) -WorkDir $OutDirAbs
    Invoke-Native -FilePath $ExePath -Arguments @("-svc", "start") -WorkDir $OutDirAbs
    Write-Host "Windows サービス登録・起動が完了しました。" -ForegroundColor Green
} else {
    Write-Host "[4/4] 起動コマンド例: $ExePath -config $cfgAbs" -ForegroundColor Gray
}
