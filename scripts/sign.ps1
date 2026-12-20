# Muse Cleaner release signing (Authenticode, SHA256 + RFC3161 timestamp).
# Prereqs: Windows SDK signtool.exe on PATH; code-signing certificate in the
# CurrentUser\My store (e.g. Certum SimplySign Desktop logged in).
# Usage: .\sign.ps1 .\muse-cleaner-v0.6.2-gui.exe .\muse-cleaner-v0.6.2.exe
param(
  [Parameter(Mandatory = $true, ValueFromRemainingArguments = $true)]
  [string[]]$Files,
  [string]$SubjectLike = "*Open Source Developer*",
  [string]$TimestampUrl = "http://timestamp.digicert.com"
)
$ErrorActionPreference = "Stop"
$cert = Get-ChildItem Cert:\CurrentUser\My -CodeSigningCert |
  Where-Object { $_.Subject -like $SubjectLike } |
  Sort-Object NotAfter -Descending | Select-Object -First 1
if (-not $cert) { throw "No code-signing certificate matching $SubjectLike in CurrentUser\My" }
Write-Host "Signer: $($cert.Subject)  thumbprint $($cert.Thumbprint)  expires $($cert.NotAfter)"
foreach ($f in $Files) {
  Write-Host "Signing $f"
  & signtool sign /fd SHA256 /sha1 $cert.Thumbprint /tr $TimestampUrl /td SHA256 /d "Muse Cleaner" $f
  if ($LASTEXITCODE -ne 0) { throw "signtool sign failed for $f" }
  & signtool verify /pa /v $f
  if ($LASTEXITCODE -ne 0) { throw "signtool verify failed for $f" }
  $h = (Get-FileHash $f -Algorithm SHA256).Hash.ToLower()
  Write-Host "SHA256 $h  $f"
}
Write-Host "Done. Next: upload to VirusTotal, submit to Microsoft Defender developer portal, publish hashes with the release."
