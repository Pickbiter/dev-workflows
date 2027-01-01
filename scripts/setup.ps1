# Dot-source in PowerShell. Temporary activation only affects this process and its children.
if ($MyInvocation.InvocationName -ne '.') {
    Write-Error 'Use . .\setup.ps1 to run in the current terminal.'
    return
}
& {
    $PSNativeCommandUseErrorActionPreference = $false
    $manager = Join-Path $PSScriptRoot 'dev-workflows.exe'
    if ($HOME -ne $env:USERPROFILE -or !(Test-Path -LiteralPath $manager -PathType Leaf)) {
        Write-Error 'Check the extracted manager and the user profile before installation.'
        return
    }
    $cmd = Get-Command dev-workflows -ErrorAction SilentlyContinue
    $session = Get-Variable DevWorkflowsSession016 -Scope Global -ErrorAction SilentlyContinue
    if ($cmd -and $cmd.CommandType -ne 'Application' -and
        !($cmd.CommandType -eq 'Function' -and $session -and [object]::ReferenceEquals($cmd.ScriptBlock, $session.Value.Block))) {
        & $manager setup --shell-setup --shell-conflict @args
    } else {
        & $manager setup --shell-setup @args
    }
    if ($LASTEXITCODE -eq 10) {
        $global:LASTEXITCODE = 0
        . (Join-Path $HOME '.dev-workflows\shell\activate.ps1') --after-setup
    }
} @args
