# Runs without Windows Forms: parse both scripts and exercise their actual
# configuration helpers on Windows or on a developer machine with pwsh.
param([string]$ConfigFixturePath = '')
$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
$Installer = Join-Path $Root 'cmd/installer/install.ps1'

foreach ($Path in @($Installer, (Join-Path $Root 'cmd/installer/uninstall.ps1'))) {
    $ParseErrors = $null
    $Tokens = $null
    $Ast = [Management.Automation.Language.Parser]::ParseFile($Path, [ref]$Tokens, [ref]$ParseErrors)
    if ($ParseErrors.Count -gt 0) { throw ($ParseErrors.Message -join [Environment]::NewLine) }
    if ($Path -eq $Installer) {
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
} finally {
    if (Test-Path -LiteralPath $Temporary) { Remove-Item -LiteralPath $Temporary -Recurse -Force }
}
Write-Output 'Installer/uninstaller syntax, URL validation and credential serialization: PASS'
