# Managed by dev-workflows. Scope helpers locally even when dot-sourced.
& {
    param($Mode)
    $quiet = $Mode -eq '--startup'
    $manager = Join-Path $HOME '.local\bin\dev-workflows.exe'
    $dir = Join-Path $HOME '.dev-workflows\bin'
    $file = Join-Path $dir 'dev-workflows.exe'
    if ($HOME -ne $env:USERPROFILE -or !(Test-Path -LiteralPath $manager -PathType Leaf)) {
        if (!$quiet) { Write-Error 'Cannot find the installed dev-workflows manager.' }
        return
    }
    $cmd = Get-Command dev-workflows -ErrorAction SilentlyContinue
    $state = Get-Variable DevWorkflowsSession016 -Scope Global -ErrorAction SilentlyContinue
    if ($cmd) {
        if ($quiet) { return }
        $registered = $false
        if ($cmd.CommandType -eq 'Application' -and $cmd.Path -in @(
            $manager, $file, (Join-Path $HOME 'bin\dev-workflows.exe'),
            (Join-Path $HOME 'tools\bin\dev-workflows.exe'), (Join-Path $HOME 'scripts\bin\dev-workflows.exe'),
            (Join-Path $HOME 'commands\dev-workflows.exe'))) {
            # Setup already verified its selected entry. Direct activation
            # must not mistake an unrelated file in a candidate for ours.
            $registered = $Mode -eq '--after-setup'
            if (!$registered) {
                $PSNativeCommandUseErrorActionPreference = $false
                $json = & $manager doctor --check-command --json 2>$null
                if ($LASTEXITCODE -eq 0) {
                    $report = $json | ConvertFrom-Json
                    $registered = $report.commandAccess.childProcess -eq 'passed' -and
                        $cmd.Path -eq (Join-Path $HOME $report.commandAccess.path)
                }
            }
        }
        if ($cmd.CommandType -eq 'Function' -and $state -and
            [object]::ReferenceEquals($cmd.ScriptBlock, $state.Value.Block)) {
            Write-Host 'Already enabled in this session. Run dev-workflows doctor --check-command'
        } elseif ($registered) {
            Write-Host 'Available on PATH. Run dev-workflows doctor --check-command'
        } else {
            Write-Host 'Existing dev-workflows command preserved. Inspect with Get-Command dev-workflows -All'
            Write-Host '& "$HOME\.local\bin\dev-workflows.exe" doctor'
        }
        return
    }
    if ($state) {
        if (!$quiet) { Write-Warning 'Session variable already in use. Preserved existing settings.' }
        return
    }
    $before = $env:PATH
    $sep = [IO.Path]::PathSeparator
    if ($before -and !$dir.Contains([string]$sep) -and
        (Test-Path -LiteralPath $file -PathType Leaf) -and
        ($before -split [regex]::Escape([string]$sep)) -notcontains $dir -and
        @(Get-ChildItem -LiteralPath $dir -Force -ErrorAction Stop).Count -eq 1 -and
        !(@(Get-Item -LiteralPath $file,$dir,(Join-Path $HOME '.dev-workflows') -Force -ErrorAction Stop |
            Where-Object { $_.Attributes -band [IO.FileAttributes]::ReparsePoint }).Count)) {
        $env:PATH = "$before$sep$dir"
    }
    function global:dev-workflows {
        $manager = Join-Path $HOME '.local\bin\dev-workflows.exe'
        $activate = Join-Path $HOME '.dev-workflows\shell\activate.ps1'
        if ((Test-Path -LiteralPath $manager -PathType Leaf) -and (Test-Path -LiteralPath $activate -PathType Leaf)) {
            & $manager @args
            $exitCode = $LASTEXITCODE
        } else {
            $exitCode = 127
            Write-Warning 'Manager or activation script removed. Cleared the temporary command in this session.'
        }
        if (!(Test-Path -LiteralPath $manager -PathType Leaf) -or !(Test-Path -LiteralPath $activate -PathType Leaf)) {
            $saved = Get-Variable DevWorkflowsSession016 -Scope Global -ErrorAction SilentlyContinue
            if ($saved -and [object]::ReferenceEquals($MyInvocation.MyCommand.ScriptBlock, $saved.Value.Block)) {
                if ($env:PATH -ceq $saved.Value.After) { $env:PATH = $saved.Value.Before }
                Remove-Variable DevWorkflowsSession016 -Scope Global
                Remove-Item -LiteralPath Function:\dev-workflows
            }
        }
        $global:LASTEXITCODE = $exitCode
    }
    $global:DevWorkflowsSession016 = @{
        Block = (Get-Command dev-workflows -CommandType Function).ScriptBlock
        Before = $before
        After = $env:PATH
    }
    if (!$quiet) {
        if ($env:PATH -ceq $before) { Write-Host 'Enabled in this terminal only. Child process PATH is unchanged.' }
        else { Write-Host 'Enabled in this terminal and its child processes. Run dev-workflows doctor --check-command' }
        Write-Host 'In a separate terminal, if needed, run . "$HOME\.dev-workflows\shell\activate.ps1"'
    }
} $(if ($args.Count) { $args[0] })
