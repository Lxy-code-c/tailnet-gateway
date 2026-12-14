$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
if (-not $env:TS_AUTHKEY) { throw "请先设置环境变量 TS_AUTHKEY" }
if (-not $env:TNGATEWAY_TOKEN -or $env:TNGATEWAY_TOKEN.Length -lt 16) { throw "TNGATEWAY_TOKEN 至少 16 个字符" }
.\tngateway.exe -config config.json
