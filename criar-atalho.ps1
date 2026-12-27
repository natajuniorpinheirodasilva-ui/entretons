# Monta o programa e põe o atalho "Entretons" na área de trabalho.
$ErrorActionPreference = 'Stop'
$api = Join-Path $PSScriptRoot 'api'
$exe = Join-Path $api 'Entretons.exe'

Push-Location $api
try {
    # Sem a janela preta de terminal.
    go build -ldflags '-H windowsgui' -o $exe .
    if ($LASTEXITCODE -ne 0) { throw 'Não deu para montar o programa. Se ele estiver aberto, encerre o Entretons.exe e tente de novo.' }
} finally { Pop-Location }

$atalho = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path ([Environment]::GetFolderPath('Desktop')) 'Entretons.lnk'))
$atalho.TargetPath = $exe
$atalho.Arguments = '-janela'
$atalho.WorkingDirectory = $api
$atalho.IconLocation = Join-Path $PSScriptRoot 'web\public\entretons.ico'
$atalho.Description = 'Livros com música e efeitos sonoros'
$atalho.Save()
"Atalho criado: $($atalho.FullName)"
