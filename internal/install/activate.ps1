# Managed by dev-workflows. Dot-source in PowerShell.
if ($HOME -ne $env:USERPROFILE -or -not (Test-Path -LiteralPath (Join-Path $HOME '.local\bin\dev-workflows.exe') -PathType Leaf)) {
    Write-Error 'Cannot find the installed dev-workflows manager.'
} elseif (Get-Command dev-workflows -ErrorAction SilentlyContinue) {
    if ($args -contains '--after-setup' -and (Get-Command dev-workflows).CommandType -eq 'Application' -and
        (Get-Command dev-workflows).Path -in @((Join-Path $HOME '.local\bin\dev-workflows.exe'), (Join-Path $HOME 'bin\dev-workflows.cmd'))) {
        Write-Host 'Available on PATH in this terminal. Run dev-workflows doctor'
    } else {
        Write-Host 'Existing dev-workflows command preserved. Inspect with Get-Command dev-workflows -All'
        Write-Host 'To check this installation, run the following command.'
        Write-Host '& "$HOME\.local\bin\dev-workflows.exe" doctor'
    }
} else {
    function global:dev-workflows {
        if (!(Test-Path -LiteralPath (Join-Path $HOME '.local\bin\dev-workflows.exe') -PathType Leaf) -or
            !(Test-Path -LiteralPath (Join-Path $HOME '.dev-workflows\shell\activate.ps1') -PathType Leaf)) {
            Remove-Item -LiteralPath Function:\dev-workflows
            $global:LASTEXITCODE = 127
            Write-Warning 'Manager or activation script removed. Cleared the temporary command in this session.'
            return
        }
        & (Join-Path $HOME '.local\bin\dev-workflows.exe') @args
        $global:LASTEXITCODE = $LASTEXITCODE
    }
    Write-Host 'Enabled in this terminal. Run dev-workflows doctor'
    Write-Host 'If needed in a new terminal, run . "$HOME\.dev-workflows\shell\activate.ps1"'
}
