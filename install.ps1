& {
    param([string[]] $Options)
    $ErrorActionPreference = 'Stop'
    $arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64' -or $env:PROCESSOR_ARCHITEW6432 -eq 'ARM64') { 'arm64' } else { 'amd64' }
    $base = 'https://github.com/furmish/agent-awake/releases/download/v0.1.0'
    $name = "agent-awake-windows-$arch.exe"
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $exe = Join-Path $tmp $name
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $exe
        $checksums = Join-Path $tmp "checksums.txt"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile $checksums
        $list = Get-Content -Raw -LiteralPath $checksums
        $row = $list -split "`n" | Where-Object { ($_ -split '\s+')[1] -eq $name }
        if (!$row -or (Get-FileHash -Algorithm SHA256 $exe).Hash -ne ($row -split '\s+')[0]) {
            throw 'Agent Awake checksum mismatch'
        }
        & $exe install @Options
        if ($LASTEXITCODE -ne 0) { throw 'Agent Awake installation failed' }
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force
    }
} -Options $args
