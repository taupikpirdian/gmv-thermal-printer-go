# Runs without Windows Forms: parse both scripts and exercise their actual
# configuration helpers on Windows or on a developer machine with pwsh.
param([string]$ConfigFixturePath = '')
$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
$Installer = Join-Path $Root 'cmd/installer/install.ps1'
$Startup = Join-Path $Root 'cmd/installer/startup.ps1'

foreach ($Path in @($Installer, (Join-Path $Root 'cmd/installer/uninstall.ps1'), $Startup)) {
    $ParseErrors = $null
    $Tokens = $null
    $Ast = [Management.Automation.Language.Parser]::ParseFile($Path, [ref]$Tokens, [ref]$ParseErrors)
    if ($ParseErrors.Count -gt 0) { throw ($ParseErrors.Message -join [Environment]::NewLine) }
    if ($Path -eq $Installer -or $Path -eq $Startup) {
        foreach ($Function in $Ast.FindAll({
            param($Node)
            $Node -is [Management.Automation.Language.FunctionDefinitionAst]
        }, $false)) {
            Invoke-Expression $Function.Extent.Text
        }
    }
}

function Assert-True([bool]$Condition, [string]$Message) {
    if (!$Condition) { throw $Message }
}

$Missing = [Runtime.InteropServices.COMException]::new('Missing task', -2147024894)
$Wrapped = [Management.Automation.MethodInvocationException]::new('Wrapped COM failure', $Missing)
Assert-True (Test-TaskNotFound ([pscustomobject]@{ Exception = $Wrapped })) 'Wrapped missing-task error was not recognized'
$Denied = [UnauthorizedAccessException]::new('Task access denied')
Assert-True (!(Test-TaskNotFound ([pscustomobject]@{ Exception = $Denied }))) 'Task access denial was treated as a missing task'

# Exercise the actual task definition builder without a Windows COM service.
$DefinitionFixture = [pscustomobject]@{
    RegistrationInfo = [pscustomobject]@{ Description = '' }
    Principal = [pscustomobject]@{ UserId = ''; LogonType = 0; RunLevel = 1 }
    Settings = [pscustomobject]@{
        Enabled = $false; StartWhenAvailable = $false; AllowDemandStart = $false
        RunOnlyIfIdle = $true; RunOnlyIfNetworkAvailable = $true
        DisallowStartIfOnBatteries = $true; StopIfGoingOnBatteries = $true
        ExecutionTimeLimit = ''; RestartInterval = ''; RestartCount = 0; MultipleInstances = 0
        IdleSettings = [pscustomobject]@{ StopOnIdleEnd = $true }
    }
    Triggers = [pscustomobject]@{ Item = [pscustomobject]@{ UserId = ''; Delay = ''; Enabled = $false; Type = 0 } }
    Actions = [pscustomobject]@{ Item = [pscustomobject]@{ Path = ''; WorkingDirectory = ''; Type = -1 } }
}
$DefinitionFixture.Triggers | Add-Member ScriptMethod Create { param($Type) $this.Item.Type = $Type; return $this.Item }
$DefinitionFixture.Actions | Add-Member ScriptMethod Create { param($Type) $this.Item.Type = $Type; return $this.Item }
$ServiceFixture = [pscustomobject]@{ Definition = $DefinitionFixture }
$ServiceFixture | Add-Member ScriptMethod NewTask { param($Flags) return $this.Definition }
$AgentTaskUserSID = 'S-1-5-21-test-user'
$InstallFixture = Join-Path ([IO.Path]::GetTempPath()) 'GMV install path with spaces'
$Definition = New-AgentStartupDefinition $ServiceFixture $InstallFixture
Assert-True ($Definition.Principal.UserId -eq $AgentTaskUserSID -and $Definition.Principal.LogonType -eq 3 -and $Definition.Principal.RunLevel -eq 0) 'Task is not standard interactive user'
Assert-True ($Definition.Triggers.Item.Type -eq 9 -and $Definition.Triggers.Item.Delay -eq 'PT30S' -and $Definition.Triggers.Item.UserId -eq $AgentTaskUserSID) 'Logon trigger is incorrect'
Assert-True ($Definition.Settings.RestartInterval -eq 'PT1M' -and $Definition.Settings.RestartCount -eq 999 -and $Definition.Settings.ExecutionTimeLimit -eq 'PT0S') 'Task restart/runtime policy is incorrect'
Assert-True ($Definition.Settings.MultipleInstances -eq 2 -and !$Definition.Settings.DisallowStartIfOnBatteries -and !$Definition.Settings.StopIfGoingOnBatteries -and !$Definition.Settings.RunOnlyIfNetworkAvailable) 'Task instance/battery/network policy is incorrect'
Assert-True ($Definition.Actions.Item.Path -eq (Join-Path $InstallFixture 'garuda-print-agent.exe') -and $Definition.Actions.Item.WorkingDirectory -eq $InstallFixture) 'Task path or working directory is incorrect'

$StatusPath = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString() + '.log')
try {
    try { throw 'DO-NOT-LOG-this-MQTT-password' } catch {
        Write-SetupStage 'wizard-failed' $_
    }
    $Diagnostic = [IO.File]::ReadAllText($StatusPath)
    Assert-True ($Diagnostic.Contains('stage=wizard-failed')) 'Startup failure stage was not recorded'
    Assert-True ($Diagnostic.Contains('error_type=')) 'Failure type was not recorded'
    Assert-True (!$Diagnostic.Contains('DO-NOT-LOG')) 'Startup diagnostics leaked an exception message'
} finally {
    if (Test-Path -LiteralPath $StatusPath) { Remove-Item -LiteralPath $StatusPath -Force }
    $StatusPath = ''
}

Assert-True (Test-ServerURL 'wss://mqtt.example.test:443/mqtt' 'wss') 'Valid WSS rejected'
foreach ($URL in @(
    'ws://mqtt.example.test/mqtt', 'tcp://mqtt.example.test:1883',
    'wss:///mqtt', 'wss://user:secret@mqtt.example.test/mqtt',
    'wss://mqtt.example.test/mqtt?password=secret', 'wss://mqtt.example.test/mqtt#fragment'
)) {
    Assert-True (!(Test-ServerURL $URL 'wss')) 'Unsafe MQTT URL accepted'
}
Assert-True (Test-ServerURL 'https://example.test/subdirectory' 'https') 'Website subdirectory rejected'
Assert-True (!(Test-ServerURL 'http://example.test' 'https')) 'Plain HTTP website accepted'

$Temporary = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString())
try {
    [IO.Directory]::CreateDirectory($Temporary) | Out-Null
    $Path = Join-Path $Temporary '.env'
    # ASCII source also works under Windows PowerShell 5.1 without a BOM.
    $Password = '  p@ss"''=$#\' + [char]0x96EA + '  '
    $Settings = [ordered]@{
        MQTT_USERNAME = 'installer-test-user'
        MQTT_PASSWORD = $Password
        MQTT_CREDENTIAL_TARGET = ''
        MQTT_PASSWORD_FILE = ''
    }
    [IO.File]::WriteAllLines($Path, [string[]](ConvertTo-DotEnv $Settings), [Text.UTF8Encoding]::new($false))
    $Bytes = [IO.File]::ReadAllBytes($Path)
    Assert-True (!($Bytes[0] -eq 0xEF -and $Bytes[1] -eq 0xBB -and $Bytes[2] -eq 0xBF)) 'UTF-8 BOM written'
    $Loaded = Read-Settings $Path
    Assert-True ($Loaded['MQTT_PASSWORD'] -ceq $Password) 'Password did not round-trip'
    Assert-True ($Loaded.Contains('MQTT_CREDENTIAL_TARGET') -and $Loaded['MQTT_CREDENTIAL_TARGET'] -eq '') 'Empty credential override lost'
    foreach ($Invalid in @(
        [ordered]@{ MQTT_PASSWORD = "secret$([char]10)MQTT_USERNAME=injected" },
        [ordered]@{ MQTT_PASSWORD = "secret$([char]13)injected" },
        [ordered]@{ MQTT_PASSWORD = "secret$([char]0)injected" },
        [ordered]@{ 'BAD=KEY' = 'injected' }
    )) {
        $Rejected = $false
        try { ConvertTo-DotEnv $Invalid | Out-Null } catch [ArgumentException] { $Rejected = $true }
        Assert-True $Rejected 'Unsafe dotenv input accepted'
    }
    if ($ConfigFixturePath) { [IO.File]::Copy($Path, $ConfigFixturePath, $true) }

    $LegacyConfigDir = Join-Path $Temporary 'GarudaPrintAgent'
    $LegacyConfigPath = Join-Path $LegacyConfigDir '.env'
    $ConfigDir = Join-Path $Temporary 'GMVPrintAgent'
    $ConfigPath = Join-Path $ConfigDir '.env'
    [IO.Directory]::CreateDirectory($LegacyConfigDir) | Out-Null
    [IO.Directory]::CreateDirectory($ConfigDir) | Out-Null
    [IO.File]::WriteAllLines($LegacyConfigPath, @('MQTT_USERNAME=old', 'AGENT_DATA_DIR=custom-state'))
    $Loaded = Read-InstalledSettings
    Assert-True ($Loaded['MQTT_USERNAME'] -eq 'old') 'Older installation did not prefill settings'
    Assert-True (Test-Path -LiteralPath $LegacyConfigPath) 'Reading settings removed the old config before saving'
    [IO.File]::WriteAllLines($ConfigPath, @('MQTT_USERNAME=current'))
    $Loaded = Read-InstalledSettings
    Assert-True ($Loaded['MQTT_USERNAME'] -eq 'current') 'Current GMV settings did not take priority'
    Assert-True ($Loaded['AGENT_DATA_DIR'] -eq 'custom-state') 'Migration lost the custom state location'
    [IO.File]::WriteAllLines($ConfigPath, [string[]](ConvertTo-DotEnv $Loaded))
    $StatePath = Join-Path $ConfigDir 'device.json'
    [IO.File]::WriteAllText($StatePath, 'existing-device-state')
    $UnknownPath = Join-Path $LegacyConfigDir 'keep.txt'
    [IO.File]::WriteAllText($UnknownPath, 'other-file')
    Remove-MigratedSettings
    Assert-True (!(Test-Path -LiteralPath $LegacyConfigPath)) 'Migrated legacy config was retained'
    Assert-True (Test-Path -LiteralPath $UnknownPath) 'Migration removed unrelated legacy files'
    Assert-True ([IO.File]::ReadAllText($StatePath) -eq 'existing-device-state') 'Migration changed device state'
    Remove-Item -LiteralPath $UnknownPath
    Remove-MigratedSettings
    Assert-True (!(Test-Path -LiteralPath $LegacyConfigDir)) 'Empty legacy directory was retained'
    Assert-True ((Read-Settings $ConfigPath)['AGENT_DATA_DIR'] -eq 'custom-state') 'Saved migration lost settings'
} finally {
    if (Test-Path -LiteralPath $Temporary) { Remove-Item -LiteralPath $Temporary -Recurse -Force }
}
Write-Output 'Installer/uninstaller syntax, startup definition, URL validation, credential serialization and config migration: PASS'
