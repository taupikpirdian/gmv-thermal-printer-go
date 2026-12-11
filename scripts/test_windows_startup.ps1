# Run on Windows as a standard interactive user. -Register also creates/updates/
# removes a uniquely named test task; it never changes the production task.
param([switch]$Register)
$ErrorActionPreference = 'Stop'
. (Join-Path (Split-Path -Parent $PSScriptRoot) 'cmd/installer/startup.ps1')

function Assert-True([bool]$Condition, [string]$Message) {
    if (!$Condition) { throw $Message }
}

$Fixture = Join-Path ([IO.Path]::GetTempPath()) ('GMV startup test ' + [Guid]::NewGuid().ToString())
$Service = New-Object -ComObject 'Schedule.Service'
$Service.Connect()
$Definition = New-AgentStartupDefinition $Service $Fixture
Assert-True ($Definition.Principal.UserId -eq $AgentTaskUserSID) 'Wrong task user'
Assert-True ($Definition.Principal.LogonType -eq 3) 'Task is not InteractiveToken'
Assert-True ($Definition.Principal.RunLevel -eq 0) 'Task requests elevation'
Assert-True ($Definition.Triggers.Count -eq 1) 'Duplicate triggers'
Assert-True ($Definition.Triggers.Item(1).Type -eq 9) 'Trigger is not logon'
Assert-True ($Definition.Triggers.Item(1).UserId -eq $AgentTaskUserSID) 'Logon trigger user differs'
Assert-True ($Definition.Triggers.Item(1).Delay -eq 'PT30S') 'Wrong startup delay'
Assert-True ($Definition.Settings.RestartInterval -eq 'PT1M') 'Wrong restart interval'
Assert-True ($Definition.Settings.RestartCount -eq 999) 'Wrong restart attempts'
Assert-True ($Definition.Settings.ExecutionTimeLimit -eq 'PT0S') 'Execution time is limited'
Assert-True ($Definition.Settings.MultipleInstances -eq 2) 'Parallel task instances allowed'
Assert-True (!$Definition.Settings.DisallowStartIfOnBatteries) 'Battery startup is blocked'
Assert-True (!$Definition.Settings.StopIfGoingOnBatteries) 'Switching to battery stops the agent'
Assert-True (!$Definition.Settings.RunOnlyIfNetworkAvailable) 'Offline startup is blocked'
Assert-True ($Definition.Actions.Item(1).Path -eq (Join-Path $Fixture 'garuda-print-agent.exe')) 'Executable path differs'
Assert-True ($Definition.Actions.Item(1).WorkingDirectory -eq $Fixture) 'Working directory differs'
Assert-True (!$Definition.Actions.Item(1).Arguments) 'Unexpected headless/hidden arguments'
Write-Output 'Startup task definition: PASS'

if ($Register) {
    $AgentTaskFolderName = 'GMVPrintAgent-Test-' + [Guid]::NewGuid().ToString()
    try {
        [IO.Directory]::CreateDirectory($Fixture) | Out-Null
        Copy-Item -LiteralPath (Join-Path $env:WINDIR 'System32/whoami.exe') -Destination (Join-Path $Fixture 'garuda-print-agent.exe')
        Assert-True (Get-AgentStartupPreference $false) 'Fresh install is not enabled by default'
        Assert-True (!(Get-AgentStartupPreference $true)) 'Upgrade without startup task changed preference'
        Set-AgentStartup $true $Fixture
        Set-AgentStartup $true $Fixture
        $Context = Get-AgentTaskContext
        Assert-True ($Context.Folder.GetTasks(1).Count -eq 1) 'Repeated registration created duplicates'
        Assert-True (Get-AgentStartupPreference $true) 'Enabled preference was not retained'
        $Task = $Context.Folder.GetTask($AgentTaskName)
        $Task.Enabled = $false
        Assert-True (!(Get-AgentStartupPreference $true)) 'Disabled preference was not retained'
        $Moved = Join-Path $Fixture 'moved location'
        Set-AgentStartup $true $Moved
        $Task = $Context.Folder.GetTask($AgentTaskName)
        Assert-True ($Task.Definition.Actions.Item(1).WorkingDirectory -eq $Moved) 'Upgrade did not update the action path'
        Set-AgentStartup $false $Moved
        Set-AgentStartup $false $Moved
        Assert-True (!(Get-AgentTaskContext)) 'Opt-out did not remove the task folder'
        Write-Output 'Standard-user registration, preference, upgrade, idempotency and removal: PASS'
    } finally {
        Remove-AgentStartup
        if (Test-Path -LiteralPath $Fixture) { Remove-Item -LiteralPath $Fixture -Recurse -Force }
    }
}
