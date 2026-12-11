$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'startup.ps1')
Add-Type -AssemblyName System.Windows.Forms
$AppName = 'Garuda Print Agent'
$InstallDir = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Programs\Garuda Print Agent'

try {
    $Answer = [Windows.Forms.MessageBox]::Show(
        ('Hapus aplikasi Garuda untuk user ini?' + [Environment]::NewLine + [Environment]::NewLine +
        'Konfigurasi, Device ID, riwayat job, pengaturan printer dan log di AppData juga akan dihapus.'),
        $AppName, 'YesNo', 'Question')
    if ($Answer -ne [Windows.Forms.DialogResult]::Yes) { exit 0 }

    try {
        Remove-AgentStartup
    } catch {
        throw [ArgumentException]::new('Auto startup belum berhasil dihapus dari Windows Task Scheduler. Periksa layanan atau kebijakan Windows, lalu coba uninstall lagi.')
    }
    $Agent = Join-Path $InstallDir 'garuda-print-agent.exe'
    if (Test-Path -LiteralPath $Agent) {
        $Stop = Start-Process -FilePath $Agent -ArgumentList '-request-exit' -WorkingDirectory $InstallDir -PassThru -Wait
        if ($Stop.ExitCode -ne 0) {
            throw [ArgumentException]::new('Aplikasi belum selesai berhenti. Pilih Exit Application pada ikon System Tray GMV, lalu coba uninstall lagi.')
        }
    }

    # Remove only the application's known AppData folders for this Windows user.
    # Do this before removing the uninstaller so a failed cleanup can be retried.
    foreach ($Root in @(
        [Environment]::GetFolderPath('ApplicationData'),
        [Environment]::GetFolderPath('LocalApplicationData')
    )) {
        if ([string]::IsNullOrWhiteSpace($Root)) {
            throw 'AppData folder is unavailable.'
        }
        foreach ($Name in @('GMVPrintAgent', 'GarudaPrintAgent')) {
            $DataPath = Join-Path $Root $Name
            if (Test-Path -LiteralPath $DataPath) {
                Remove-Item -LiteralPath $DataPath -Recurse -Force
            }
        }
    }

    $Desktop = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'Garuda Print Agent.lnk'
    $MenuDir = Join-Path ([Environment]::GetFolderPath('Programs')) 'Garuda Print Agent'
    $Paths = @(
        $Desktop,
        (Join-Path $MenuDir 'Garuda Print Agent.lnk'),
        (Join-Path $MenuDir 'Uninstall Garuda Print Agent.lnk'),
        (Join-Path $InstallDir 'garuda-print-agent.exe'),
        (Join-Path $InstallDir 'app.ico'),
        (Join-Path $InstallDir 'startup.ps1'),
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
    [Windows.Forms.MessageBox]::Show('Aplikasi Garuda beserta data perangkat, konfigurasi dan log di AppData sudah dihapus.', $AppName, 'OK', 'Information') | Out-Null
} catch {
    $Message = 'Uninstall belum selesai. Tutup Garuda dari System Tray dan coba lagi.'
    if ($_.Exception -is [ArgumentException]) { $Message = $_.Exception.Message }
    [Windows.Forms.MessageBox]::Show($Message, $AppName, 'OK', 'Error') | Out-Null
    exit 1
}
