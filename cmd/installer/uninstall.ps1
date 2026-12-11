$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
$AppName = 'Garuda Print Agent'
$InstallDir = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Programs\Garuda Print Agent'

try {
    if (@(Get-Process -Name 'garuda-print-agent' -ErrorAction SilentlyContinue).Count -gt 0) {
        [Windows.Forms.MessageBox]::Show('Tutup Garuda dengan tombol Q sebelum uninstall.', $AppName, 'OK', 'Warning') | Out-Null
        exit 1
    }
    $Answer = [Windows.Forms.MessageBox]::Show(
        ('Hapus aplikasi Garuda untuk user ini?' + [Environment]::NewLine + [Environment]::NewLine +
        'Konfigurasi, Device ID, riwayat job dan pengaturan printer tetap disimpan.'),
        $AppName, 'YesNo', 'Question')
    if ($Answer -ne [Windows.Forms.DialogResult]::Yes) { exit 0 }

    $Desktop = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'Garuda Print Agent.lnk'
    $MenuDir = Join-Path ([Environment]::GetFolderPath('Programs')) 'Garuda Print Agent'
    $Paths = @(
        $Desktop,
        (Join-Path $MenuDir 'Garuda Print Agent.lnk'),
        (Join-Path $MenuDir 'Uninstall Garuda Print Agent.lnk'),
        (Join-Path $InstallDir 'garuda-print-agent.exe'),
        (Join-Path $InstallDir 'app.ico'),
        (Join-Path $InstallDir 'uninstall.ps1')
    )
    foreach ($Path in $Paths) {
        if (Test-Path -LiteralPath $Path) { Remove-Item -LiteralPath $Path -Force }
    }
    foreach ($Directory in @($MenuDir, $InstallDir)) {
        if ((Test-Path -LiteralPath $Directory) -and
            @(Get-ChildItem -LiteralPath $Directory -Force).Count -eq 0) {
            Remove-Item -LiteralPath $Directory
        }
    }
    $RegistryPath = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\GarudaPrintAgent'
    if (Test-Path -LiteralPath $RegistryPath) { Remove-Item -LiteralPath $RegistryPath }
    [Windows.Forms.MessageBox]::Show('Aplikasi Garuda sudah dihapus. Data perangkat dan konfigurasi tetap disimpan.', $AppName, 'OK', 'Information') | Out-Null
} catch {
    [Windows.Forms.MessageBox]::Show('Uninstall belum selesai. Tutup Garuda dan coba lagi.', $AppName, 'OK', 'Error') | Out-Null
    exit 1
}
