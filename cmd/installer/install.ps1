param(
    [Parameter(Mandatory = $true)][string]$PayloadPath,
    [string]$Version = 'v1.0.0',
    [string]$StatusPath = ''
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'startup.ps1')

$AppName = 'Garuda Print Agent'
$NL = [Environment]::NewLine
$InstallDir = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Programs\Garuda Print Agent'
$ConfigDir = Join-Path ([Environment]::GetFolderPath('ApplicationData')) 'GMVPrintAgent'
$ConfigPath = Join-Path $ConfigDir '.env'
$LegacyConfigDir = Join-Path ([Environment]::GetFolderPath('ApplicationData')) 'GarudaPrintAgent'
$LegacyConfigPath = Join-Path $LegacyConfigDir '.env'
$UninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\GarudaPrintAgent'
$DesktopLink = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'Garuda Print Agent.lnk'
$MenuDir = Join-Path ([Environment]::GetFolderPath('Programs')) 'Garuda Print Agent'

function Read-Settings([string]$Path) {
    $Settings = [ordered]@{}
    if (Test-Path -LiteralPath $Path) {
        foreach ($Line in [IO.File]::ReadAllLines($Path)) {
            $Line = $Line.Trim()
            if (!$Line -or $Line.StartsWith('#')) { continue }
            $Index = $Line.IndexOf('=')
            if ($Index -lt 1) { continue }
            $Key = $Line.Substring(0, $Index).Trim()
            $Value = $Line.Substring($Index + 1).Trim()
            if ($Value.Length -ge 2) {
                if (($Value.StartsWith('"') -and $Value.EndsWith('"')) -or
                    ($Value.StartsWith("'") -and $Value.EndsWith("'"))) {
                    $Value = $Value.Substring(1, $Value.Length - 2)
                }
            }
            $Settings[$Key] = $Value
        }
    }
    return ,$Settings
}

function Read-InstalledSettings {
    $Settings = Read-Settings $LegacyConfigPath
    $Current = Read-Settings $ConfigPath
    foreach ($Key in $Current.Keys) { $Settings[$Key] = $Current[$Key] }
    return ,$Settings
}

function Remove-MigratedSettings {
    # Called only after the merged settings have been saved successfully.
    if (Test-Path -LiteralPath $LegacyConfigPath) {
        Remove-Item -LiteralPath $LegacyConfigPath -Force
    }
    if ((Test-Path -LiteralPath $LegacyConfigDir) -and
        @(Get-ChildItem -LiteralPath $LegacyConfigDir -Force).Count -eq 0) {
        Remove-Item -LiteralPath $LegacyConfigDir
    }
}

function Write-SetupStage(
    [ValidateSet('wizard-starting', 'forms-loaded', 'form-created', 'form-shown',
        'installing', 'install-failed', 'installed', 'wizard-failed', 'wizard-finished')]
    [string]$Stage,
    [Management.Automation.ErrorRecord]$Failure = $null
) {
    if (!$StatusPath) { return }
    $Line = [DateTime]::UtcNow.ToString('o') + ' stage=' + $Stage
    if ($Failure) {
        # Exception messages/records may contain credentials. Log metadata only.
        $Line += ' error_type=' + $Failure.Exception.GetType().FullName
        $Line += ' line=' + $Failure.InvocationInfo.ScriptLineNumber
    }
    [IO.File]::AppendAllText($StatusPath, ($Line + [Environment]::NewLine), [Text.UTF8Encoding]::new($false))
}

function Assert-SingleLine([string]$Value) {
    if ($Value.IndexOfAny([char[]]@([char]0, [char]10, [char]13)) -ge 0) {
        throw [ArgumentException]::new('Konfigurasi tidak boleh mengandung karakter kontrol atau baris baru.')
    }
}

function Test-ServerURL([string]$Value, [string]$Scheme) {
    $Parsed = $null
    return ([Uri]::TryCreate($Value, [UriKind]::Absolute, [ref]$Parsed) -and
        $Parsed.Scheme -eq $Scheme -and $Parsed.Host -and
        !$Parsed.UserInfo -and !$Parsed.Query -and !$Parsed.Fragment)
}

function ConvertTo-DotEnv($Settings) {
    $Lines = @('# Garuda Print Agent - configured during installation')
    foreach ($Key in $Settings.Keys) {
        Assert-SingleLine ([string]$Settings[$Key])
        if ($Key -notmatch '^[A-Za-z_][A-Za-z0-9_]*$') {
            throw [ArgumentException]::new('Nama konfigurasi tidak valid.')
        }
        # The Go dotenv reader removes the outer quotes without expanding values.
        $Lines += $Key + '="' + [string]$Settings[$Key] + '"'
    }
    return $Lines
}

function Save-Settings($Settings) {
    [IO.Directory]::CreateDirectory($ConfigDir) | Out-Null
    # Only the installing user and SYSTEM can read this credential directory.
    $Acl = [Security.AccessControl.DirectorySecurity]::new()
    $Acl.SetAccessRuleProtection($true, $false)
    $Inheritance = [Security.AccessControl.InheritanceFlags]'ContainerInherit, ObjectInherit'
    foreach ($Sid in @(
        [Security.Principal.WindowsIdentity]::GetCurrent().User,
        [Security.Principal.SecurityIdentifier]::new('S-1-5-18')
    )) {
        $Rule = [Security.AccessControl.FileSystemAccessRule]::new(
            $Sid, [Security.AccessControl.FileSystemRights]::FullControl,
            $Inheritance, [Security.AccessControl.PropagationFlags]::None,
            [Security.AccessControl.AccessControlType]::Allow)
        $Acl.AddAccessRule($Rule)
    }
    Set-Acl -LiteralPath $ConfigDir -AclObject $Acl
    $Lines = ConvertTo-DotEnv $Settings
    $Temporary = Join-Path $ConfigDir ([Guid]::NewGuid().ToString() + '.tmp')
    try {
        [IO.File]::WriteAllLines($Temporary, [string[]]$Lines, [Text.UTF8Encoding]::new($false))
        $FileAcl = Get-Acl -LiteralPath $Temporary
        if (Test-Path -LiteralPath $ConfigPath) {
            [IO.File]::Replace($Temporary, $ConfigPath, $null)
        } else {
            [IO.File]::Move($Temporary, $ConfigPath)
        }
        # Replace may preserve an existing file's old ACL; reset it to inheritance.
        Set-Acl -LiteralPath $ConfigPath -AclObject $FileAcl
    } finally {
        if (Test-Path -LiteralPath $Temporary) { Remove-Item -LiteralPath $Temporary -Force }
    }
}

function New-Shortcut([string]$Path, [string]$Target, [string]$Arguments = '') {
    # DesktopDirectory follows Windows folder redirection, including OneDrive.
    [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($Path)) | Out-Null
    $Shell = New-Object -ComObject WScript.Shell
    $Shortcut = $Shell.CreateShortcut($Path)
    $Shortcut.TargetPath = $Target
    $Shortcut.Arguments = $Arguments
    $Shortcut.WorkingDirectory = $InstallDir
    $Shortcut.IconLocation = (Join-Path $InstallDir 'app.ico')
    $Shortcut.Save()
    if (!(Test-Path -LiteralPath $Path -PathType Leaf)) {
        throw [IO.IOException]::new('Shortcut was not created.')
    }
    $Saved = $Shell.CreateShortcut($Path)
    if ($Saved.TargetPath -ine $Target) {
        throw [IO.IOException]::new('Shortcut target was not saved correctly.')
    }
}

try {
    Write-SetupStage 'wizard-starting'
    Add-Type -AssemblyName System.Windows.Forms
    Add-Type -AssemblyName System.Drawing
    [System.Windows.Forms.Application]::EnableVisualStyles()
    Write-SetupStage 'forms-loaded'
    $Existing = Read-InstalledSettings
    try {
        $AutoStartupDefault = Get-AgentStartupPreference (Test-Path -LiteralPath (Join-Path $InstallDir 'garuda-print-agent.exe'))
    } catch {
        [Windows.Forms.MessageBox]::Show('Preferensi auto startup tidak dapat dibaca dari Windows Task Scheduler. Periksa layanan Task Scheduler atau kebijakan Windows, lalu jalankan installer lagi.', $AppName, 'OK', 'Error') | Out-Null
        throw
    }
    $Defaults = [ordered]@{
        MQTT_BROKER_URL = 'wss://mqtt-gmv.rancangapp.com:443/mqtt'
        MQTT_USERNAME = ''
        MQTT_PASSWORD = ''
        DEVICE_NAME = [Environment]::MachineName
        WEB_URL = ''
        PRINTER_AGENT_API_KEY = ''
    }
    foreach ($Key in @($Defaults.Keys)) {
        if ($Existing.Contains($Key)) { $Defaults[$Key] = $Existing[$Key] }
    }

    $Form = New-Object System.Windows.Forms.Form
    $Form.Text = "$AppName Setup"
    $Form.ClientSize = [Drawing.Size]::new(570, 568)
    $Form.StartPosition = 'CenterScreen'
    $Form.FormBorderStyle = 'FixedDialog'
    $Form.MaximizeBox = $false
    $Form.MinimizeBox = $false
    $Form.AutoScaleMode = 'Dpi'
    $Form.Font = [Drawing.Font]::new('Segoe UI', 9)
    $Form.Icon = [Drawing.Icon]::new((Join-Path $PayloadPath 'app.ico'))
    Write-SetupStage 'form-created'
    $Form.Add_Shown({
        Write-SetupStage 'form-shown'
        $Form.Activate()
    })

    $Heading = New-Object System.Windows.Forms.Label
    $Heading.Text = "Instal $AppName $Version"
    $Heading.Font = [Drawing.Font]::new('Segoe UI', 13, [Drawing.FontStyle]::Bold)
    $Heading.SetBounds(24, 18, 520, 30)
    $Form.Controls.Add($Heading)
    $Description = New-Object System.Windows.Forms.Label
    $Description.Text = 'Masukkan konfigurasi dari administrator Garuda.' + $NL + 'Aplikasi dipasang untuk user Windows ini, tanpa proses build.'
    $Description.SetBounds(24, 54, 520, 42)
    $Form.Controls.Add($Description)

    $Fields = [ordered]@{}
    $Labels = [ordered]@{
        MQTT_BROKER_URL = 'Server MQTT (wss://)'
        MQTT_USERNAME = 'Username MQTT'
        MQTT_PASSWORD = 'Password MQTT'
        DEVICE_NAME = 'Nama perangkat'
        WEB_URL = 'Website HTTPS (opsional)'
        PRINTER_AGENT_API_KEY = 'API key pairing (opsional)'
    }
    $Y = 108
    foreach ($Key in $Labels.Keys) {
        $Label = New-Object System.Windows.Forms.Label
        $Label.Text = $Labels[$Key]
        $Label.SetBounds(24, ($Y + 4), 182, 24)
        $Form.Controls.Add($Label)
        $Box = New-Object System.Windows.Forms.TextBox
        $Box.SetBounds(210, $Y, 332, 26)
        $Box.MaxLength = 4096
        $Box.Text = $Defaults[$Key]
        $Box.UseSystemPasswordChar = ($Key -eq 'MQTT_PASSWORD' -or $Key -eq 'PRINTER_AGENT_API_KEY')
        $Form.Controls.Add($Box)
        $Fields[$Key] = $Box
        $Y += 44
    }
    $Note = New-Object System.Windows.Forms.Label
    $Note.Text = 'Website dan API key harus diisi bersama untuk pairing browser.' + $NL +
        'Konfigurasi disimpan di %APPDATA%\GMVPrintAgent\.env.' + $NL +
        'Jika sudah terpasang, konfigurasi diperbarui; Device ID tetap.'
    $Note.SetBounds(24, 378, 520, 62)
    $Form.Controls.Add($Note)
    $Launch = New-Object System.Windows.Forms.CheckBox
    $Launch.Text = 'Jalankan Garuda setelah instalasi'
    $Launch.Checked = $true
    $Launch.SetBounds(24, 445, 350, 24)
    $Form.Controls.Add($Launch)
    $AutoStartup = New-Object System.Windows.Forms.CheckBox
    $AutoStartup.Text = 'Run GMV Print Agent automatically when Windows starts'
    $AutoStartup.Checked = $AutoStartupDefault
    $AutoStartup.SetBounds(24, 474, 520, 24)
    $Form.Controls.Add($AutoStartup)
    $Install = New-Object System.Windows.Forms.Button
    $Install.Text = 'Instal'
    $Install.SetBounds(338, 521, 98, 30)
    $Form.Controls.Add($Install)
    $Cancel = New-Object System.Windows.Forms.Button
    $Cancel.Text = 'Batal'
    $Cancel.DialogResult = 'Cancel'
    $Cancel.SetBounds(444, 521, 98, 30)
    $Form.Controls.Add($Cancel)
    $Form.AcceptButton = $Install
    $Form.CancelButton = $Cancel
    $script:Installed = $false

    $Install.Add_Click({
        $Install.Enabled = $false
        try {
            $Values = [ordered]@{}
            foreach ($Key in $Fields.Keys) {
                $Values[$Key] = $Fields[$Key].Text
                Assert-SingleLine $Values[$Key]
            }
            foreach ($Key in @('MQTT_BROKER_URL', 'MQTT_USERNAME', 'DEVICE_NAME', 'WEB_URL')) {
                $Values[$Key] = $Values[$Key].Trim()
            }
            if (!(Test-ServerURL $Values['MQTT_BROKER_URL'] 'wss')) {
                throw [ArgumentException]::new('Server MQTT harus URL wss:// yang valid, tanpa username, password, query atau fragment.')
            }
            if (!$Values['MQTT_USERNAME'] -or !$Values['MQTT_PASSWORD'] -or !$Values['DEVICE_NAME']) {
                throw [ArgumentException]::new('Username MQTT, password MQTT dan nama perangkat wajib diisi.')
            }
            $HasWebsite = ![string]::IsNullOrWhiteSpace($Values['WEB_URL'])
            $HasApiKey = ![string]::IsNullOrWhiteSpace($Values['PRINTER_AGENT_API_KEY'])
            if ($HasWebsite -ne $HasApiKey) {
                throw [ArgumentException]::new('Website dan API key pairing harus diisi bersama, atau dikosongkan keduanya.')
            }
            if ($HasWebsite -and !(Test-ServerURL $Values['WEB_URL'] 'https')) {
                throw [ArgumentException]::new('Website harus URL https:// yang valid, tanpa username, password, query atau fragment.')
            }
            if ($Values['PRINTER_AGENT_API_KEY'] -match '\s') {
                throw [ArgumentException]::new('API key pairing tidak boleh mengandung spasi atau karakter kontrol.')
            }
            if (@(Get-Process -Name 'garuda-print-agent' -ErrorAction SilentlyContinue | Where-Object { $_.SessionId -eq [Diagnostics.Process]::GetCurrentProcess().SessionId }).Count -gt 0) {
                throw [ArgumentException]::new('Pilih Exit Application pada ikon System Tray GMV sebelum menginstal atau memperbarui aplikasi.')
            }
            foreach ($Name in @('garuda-print-agent.exe', 'uninstall.ps1', 'startup.ps1', 'app.ico')) {
                if (!(Test-Path -LiteralPath (Join-Path $PayloadPath $Name))) {
                    throw [ArgumentException]::new('File installer tidak lengkap. Unduh ulang installer Garuda.')
                }
            }
            $Settings = Read-InstalledSettings
            foreach ($Key in $Values.Keys) { $Settings[$Key] = $Values[$Key] }
            $Settings['APP_VERSION'] = $Version
            # Clear higher-priority legacy credential selectors so form credentials are used.
            $Settings['MQTT_CREDENTIAL_TARGET'] = ''
            $Settings['MQTT_PASSWORD_FILE'] = ''
            $Settings['DRY_RUN'] = 'false'
            Write-SetupStage 'installing'
            [IO.Directory]::CreateDirectory($InstallDir) | Out-Null
            foreach ($Name in @('garuda-print-agent.exe', 'uninstall.ps1', 'startup.ps1', 'app.ico')) {
                $Target = Join-Path $InstallDir $Name
                $Temporary = $Target + '.new'
                try {
                    [IO.File]::Copy((Join-Path $PayloadPath $Name), $Temporary, $true)
                    if (Test-Path -LiteralPath $Target) {
                        [IO.File]::Replace($Temporary, $Target, $null)
                    } else {
                        [IO.File]::Move($Temporary, $Target)
                    }
                } finally {
                    if (Test-Path -LiteralPath $Temporary) { Remove-Item -LiteralPath $Temporary -Force }
                }
            }
            Save-Settings $Settings
            Remove-MigratedSettings
            [IO.Directory]::CreateDirectory($MenuDir) | Out-Null
            $Agent = Join-Path $InstallDir 'garuda-print-agent.exe'
            New-Shortcut $DesktopLink $Agent
            New-Shortcut (Join-Path $MenuDir 'Garuda Print Agent.lnk') $Agent
            $PowerShell = Join-Path ([Environment]::SystemDirectory) 'WindowsPowerShell\v1.0\powershell.exe'
            $UninstallArguments = '-NoLogo -NoProfile -STA -WindowStyle Hidden -ExecutionPolicy Bypass -File "' + (Join-Path $InstallDir 'uninstall.ps1') + '"'
            New-Shortcut (Join-Path $MenuDir 'Uninstall Garuda Print Agent.lnk') $PowerShell $UninstallArguments
            try {
                Set-AgentStartup $AutoStartup.Checked $InstallDir
            } catch {
                throw [ArgumentException]::new('Pengaturan auto startup gagal disimpan ke Windows Task Scheduler. Periksa layanan Task Scheduler atau kebijakan Windows, lalu coba instalasi lagi. Instalasi belum selesai.')
            }
            New-Item -Path $UninstallKey -Force | Out-Null
            $Properties = @{
                DisplayName = $AppName
                DisplayVersion = $Version
                Publisher = 'Garuda'
                InstallLocation = $InstallDir
                DisplayIcon = (Join-Path $InstallDir 'app.ico')
                UninstallString = '"' + $PowerShell + '" ' + $UninstallArguments
            }
            foreach ($Key in $Properties.Keys) {
                New-ItemProperty -Path $UninstallKey -Name $Key -Value $Properties[$Key] -PropertyType String -Force | Out-Null
            }
            foreach ($Key in @('NoModify', 'NoRepair')) {
                New-ItemProperty -Path $UninstallKey -Name $Key -Value 1 -PropertyType DWord -Force | Out-Null
            }
            $script:Installed = $true
            Write-SetupStage 'installed'
            [Windows.Forms.MessageBox]::Show(
                ('Instalasi selesai.' + $NL + $NL + 'Shortcut Garuda Print Agent sudah dibuat di Desktop.' + $NL + 'Buka Garuda dan tekan P untuk memilih printer.' + $NL + 'Koneksi MQTT akan dicoba saat aplikasi dijalankan.'),
                $AppName, 'OK', 'Information') | Out-Null
            $Form.Close()
        } catch {
            Write-SetupStage 'install-failed' $_
            # Only deliberate validation messages are displayed; other exceptions may contain secrets.
            $Message = 'Instalasi gagal. Periksa izin folder, tutup aplikasi Garuda yang sedang berjalan, lalu coba lagi.'
            if ($_.Exception -is [ArgumentException]) { $Message = $_.Exception.Message }
            [Windows.Forms.MessageBox]::Show($Message, $AppName, 'OK', 'Error') | Out-Null
        } finally {
            $Install.Enabled = $true
        }
    })
    $Form.ShowDialog() | Out-Null
    if ($script:Installed -and $Launch.Checked) {
        if ($AutoStartup.Checked) {
            try {
                Start-AgentStartup
            } catch {
                [Windows.Forms.MessageBox]::Show('Instalasi selesai, tetapi Windows Task Scheduler belum dapat menjalankan aplikasi. Buka shortcut Garuda Print Agent di Desktop; periksa Task Scheduler jika auto startup tidak berjalan saat login.', $AppName, 'OK', 'Warning') | Out-Null
                Start-Process -FilePath (Join-Path $InstallDir 'garuda-print-agent.exe') -WorkingDirectory $InstallDir -WindowStyle Normal
            }
        } else {
            Start-Process -FilePath (Join-Path $InstallDir 'garuda-print-agent.exe') -WorkingDirectory $InstallDir -WindowStyle Normal
        }
    }
    $Form.Dispose()
    Write-SetupStage 'wizard-finished'
} catch {
    Write-SetupStage 'wizard-failed' $_
    # Let the native bootstrap show the error even if Windows Forms failed to load.
    exit 1
}
