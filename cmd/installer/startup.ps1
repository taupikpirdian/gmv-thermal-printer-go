# Shared by the existing installer and uninstaller. No credentials are stored in
# Task Scheduler: InteractiveToken uses the installing user's logged-on session.
$AgentTaskName = 'GMV Print Agent'
$AgentTaskUserSID = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$AgentTaskFolderName = 'GMVPrintAgent-' + $AgentTaskUserSID

function Test-TaskNotFound($Failure) {
    # PowerShell may wrap COMException in MethodInvocationException.
    $Exception = $Failure.Exception
    while ($Exception) {
        $Code = $Exception.HResult -band 0xFFFF
        if ($Code -eq 2 -or $Code -eq 3) { return $true }
        $Exception = $Exception.InnerException
    }
    return $false
}

function Get-AgentTaskContext([bool]$Create = $false) {
    $Service = New-Object -ComObject 'Schedule.Service'
    $Service.Connect()
    $Root = $Service.GetFolder('\')
    try {
        $Folder = $Service.GetFolder(('\' + $AgentTaskFolderName))
    } catch {
        if (!(Test-TaskNotFound $_)) { throw }
        if (!$Create) { return $null }
        $Folder = $Root.CreateFolder($AgentTaskFolderName, $null)
    }
    return [pscustomobject]@{ Service = $Service; Root = $Root; Folder = $Folder }
}

function Get-AgentStartupPreference([bool]$ExistingInstall) {
    $Context = Get-AgentTaskContext
    if (!$Context) { return !$ExistingInstall }
    try {
        $Task = $Context.Folder.GetTask($AgentTaskName)
        return [bool]$Task.Enabled
    } catch {
        if (!(Test-TaskNotFound $_)) { throw }
        return !$ExistingInstall
    }
}

function New-AgentStartupDefinition($Service, [string]$InstallDirectory) {
    $Definition = $Service.NewTask(0)
    $Definition.RegistrationInfo.Description = 'Start GMV Print Agent 30 seconds after this user logs on.'
    $Definition.Principal.UserId = $AgentTaskUserSID
    $Definition.Principal.LogonType = 3 # TASK_LOGON_INTERACTIVE_TOKEN
    $Definition.Principal.RunLevel = 0 # TASK_RUNLEVEL_LUA / standard user
    $Trigger = $Definition.Triggers.Create(9) # TASK_TRIGGER_LOGON
    $Trigger.UserId = $AgentTaskUserSID
    $Trigger.Delay = 'PT30S'
    $Trigger.Enabled = $true
    $Settings = $Definition.Settings
    $Settings.Enabled = $true
    $Settings.StartWhenAvailable = $true
    $Settings.AllowDemandStart = $true
    $Settings.RunOnlyIfIdle = $false
    $Settings.RunOnlyIfNetworkAvailable = $false
    $Settings.DisallowStartIfOnBatteries = $false
    $Settings.StopIfGoingOnBatteries = $false
    $Settings.IdleSettings.StopOnIdleEnd = $false
    $Settings.ExecutionTimeLimit = 'PT0S'
    $Settings.RestartInterval = 'PT1M'
    $Settings.RestartCount = 999
    $Settings.MultipleInstances = 2 # TASK_INSTANCES_IGNORE_NEW
    $Action = $Definition.Actions.Create(0) # TASK_ACTION_EXEC
    $Action.Path = Join-Path $InstallDirectory 'garuda-print-agent.exe'
    $Action.WorkingDirectory = $InstallDirectory
    return $Definition
}

function Remove-AgentStartup {
    $Context = Get-AgentTaskContext
    if (!$Context) { return }
    try {
        $Context.Folder.DeleteTask($AgentTaskName, 0)
    } catch {
        if (!(Test-TaskNotFound $_)) { throw }
    }
    if ($Context.Folder.GetTasks(1).Count -eq 0 -and $Context.Folder.GetFolders(0).Count -eq 0) {
        $Context.Root.DeleteFolder($AgentTaskFolderName, 0)
    }
}

function Set-AgentStartup([bool]$Enabled, [string]$InstallDirectory) {
    if (!$Enabled) { Remove-AgentStartup; return }
    $Context = Get-AgentTaskContext $true
    $Definition = New-AgentStartupDefinition $Context.Service $InstallDirectory
    # TASK_CREATE_OR_UPDATE makes upgrades and repeated registration idempotent.
    $Context.Folder.RegisterTaskDefinition($AgentTaskName, $Definition, 6,
        $AgentTaskUserSID, $null, 3, $null) | Out-Null
}

function Start-AgentStartup {
    $Context = Get-AgentTaskContext
    if (!$Context) { throw 'GMV startup task is missing.' }
    $Context.Folder.GetTask($AgentTaskName).Run($null) | Out-Null
}
