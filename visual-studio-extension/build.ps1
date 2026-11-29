<#
  NebulaDrive Visual Studio 扩展一键构建。
  不依赖 Visual Studio IDE，仅需 .NET SDK 6/8/10（本机已装）。

  用法：
    powershell -ExecutionPolicy Bypass -File build.ps1
  产物：
    artifacts/NebulaDrive.vsix
#>
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path

Write-Host '==> 1/3 编译控件库 (net472 / net6 / net8 / net10)' -ForegroundColor Cyan
dotnet build (Join-Path $root 'src/NebulaDrive.Controls/NebulaDrive.Controls.csproj') -c Debug -v q
if ($LASTEXITCODE -ne 0) { throw '控件库编译失败' }

Write-Host '==> 2/3 编译 VSIX 本体 (net472)' -ForegroundColor Cyan
dotnet build (Join-Path $root 'src/NebulaDrive.Vsix/NebulaDrive.Vsix.csproj') -c Debug -v q
if ($LASTEXITCODE -ne 0) { throw 'VSIX 本体编译失败' }

Write-Host '==> 3/3 封装 .vsix' -ForegroundColor Cyan
python (Join-Path $root 'tools/pack_vsix.py')
if ($LASTEXITCODE -ne 0) { throw '封包失败' }

Write-Host 'OK: artifacts/NebulaDrive.vsix' -ForegroundColor Green
