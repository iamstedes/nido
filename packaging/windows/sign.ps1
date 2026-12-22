# Signs one file for the Windows installer: Tauri calls it for the app, agentctl, the uninstaller and
# the installer (.github/workflows/desktop-release.yml, docs/releasing.md).
#
#   pwsh -NoProfile -File sign.ps1 <file>
#
# WINDOWS_CERT_PFX       the certificate and its key, a .pfx in base64
# WINDOWS_CERT_PASSWORD  its password
param([Parameter(Mandatory)][string]$File)
$ErrorActionPreference = 'Stop'

if (-not $env:WINDOWS_CERT_PFX) { throw 'WINDOWS_CERT_PFX is not set' }
$bytes = [Convert]::FromBase64String($env:WINDOWS_CERT_PFX)
# In memory only: no copy of the key on disk, no password on a command line.
$cert = [Security.Cryptography.X509Certificates.X509Certificate2]::new($bytes, $env:WINDOWS_CERT_PASSWORD)
try {
  $s = Set-AuthenticodeSignature -FilePath $File -Certificate $cert -HashAlgorithm SHA256 `
    -IncludeChain NotRoot -TimestampServer 'http://timestamp.digicert.com'
  if ($s.Status -ne 'Valid') { throw "$File is not signed: $($s.Status) $($s.StatusMessage)" }
} finally {
  $cert.Dispose()
}
