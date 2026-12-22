$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$h = @{ 'X-Ksiazkomat' = '1' }
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
function Shot($n) {
  $r = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $b = New-Object Drawing.Bitmap $r.Width, $r.Height
  [Drawing.Graphics]::FromImage($b).CopyFromScreen(0, 0, 0, 0, $b.Size); $b.Save("$PWD/t/$n.png")
}
function Check($n, $ok) { if ($ok) { "OK   $n" } else { "ŹLE  $n"; Shot 'blad'; Get-ChildItem $env:APPDATA/Ksiazkomat -Recurse -Filter dziennik.txt | Get-Content; exit 1 } }
function Until($f, $s = 40) { for ($i = 0; $i -lt $s * 2; $i++) { try { $v = & $f; if ($v) { return $v } } catch {}; Start-Sleep -Milliseconds 500 }; $null }
$www = Start-Process python -ArgumentList '-m', 'http.server', '8200', '--bind', '127.0.0.1' -WorkingDirectory t/www -PassThru -WindowStyle Hidden
$d = "$env:APPDATA/Ksiazkomat"
Start-Process t/Ksiazkomat.exe
$a = Until { Get-Content "$d/okno.txt" }
Check 'program wystartował i założył folder w AppData' $a
$u = "http://$a"
Check 'baza tytułów wczytana' (Until { (Invoke-RestMethod "$u/api/status").ready })
Check 'okno Edge jest otwarte' (Until { Get-Process msedge -ErrorAction SilentlyContinue | Where-Object MainWindowTitle -like '*mat*' })
$b = @{ title = 'Lalka'; author = 'Bolesław Prus'; genre = 'Powieść'; pages = 730; date = (Get-Date -Format 'yyyy-MM-dd') } | ConvertTo-Json
Invoke-RestMethod "$u/api/books" -Method Post -Headers $h -Body ([Text.Encoding]::UTF8.GetBytes($b)) | Out-Null
Check 'książka zapisana na dysku' ((Get-Content "$d/ksiazki.json" -Raw -Encoding utf8) -like '*Bolesław Prus*')
$w = @{ title = 'Hobbit'; author = 'J. R. R. Tolkien'; genre = 'Fantasy'; pages = 348 } | ConvertTo-Json
Invoke-RestMethod "$u/api/want" -Method Post -Headers $h -Body ([Text.Encoding]::UTF8.GetBytes($w)) | Out-Null
Start-Sleep 5; Shot '1-program'
Invoke-RestMethod "$u/api/demo" -Method Post -Headers $h | Out-Null
$pa = Until { Get-Content "$d/pokaz/okno.txt" }
Check 'pokaz otwarty osobno' (Until { (Invoke-RestMethod "http://$pa/api/library").books.Count -gt 25 })
Start-Sleep 25; Shot '2-pokaz'
Until { (Invoke-RestMethod "http://$pa/api/status").coversLeft -eq 0 } 360 | Out-Null
$cov = @((Invoke-RestMethod "http://$pa/api/library").books | Where-Object cover)
"Okładki w pokazie: $($cov.Count) z 32, brak: $(((Invoke-RestMethod "http://$pa/api/library").books | Where-Object { -not $_.cover } | ForEach-Object title) -join ', ')"
Check 'okładki pobierają się same' ($cov.Count -ge 24)
Shot '3-okladki'
Check 'prawdziwa lista bez zmian' ((Invoke-RestMethod "$u/api/library").books.Count -eq 1)
Get-CimInstance Win32_Process -Filter "name='msedge.exe'" | Where-Object CommandLine -like '*pokaz*' | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
Check 'pokaz kończy pracę po zamknięciu okna' (Until { @(Get-Process Ksiazkomat).Count -eq 1 } 30)
Check 'widzi aktualizację' (Until { Invoke-RestMethod "$u/api/update/check" -Method Post -Headers $h | Out-Null; (Invoke-RestMethod "$u/api/status").update.version -eq '1.1.0' })
Invoke-RestMethod "$u/api/update" -Method Post -Headers $h | Out-Null
Check 'zaktualizował się sam' (Until { (Invoke-RestMethod "$u/api/status").version -eq '1.1.0' })
Check 'lista przetrwała aktualizację' ((Invoke-RestMethod "$u/api/library").books.Count -eq 1)
Check 'lista do przeczytania przetrwała aktualizację' ((Invoke-RestMethod "$u/api/library").want.Count -eq 1)
Check 'stary plik posprzątany' (Until { -not (Test-Path t/*.stary*) } 20)
Start-Sleep 12
Check 'okno przejęte przez nową wersję' ((Invoke-RestMethod "$u/api/status").version -eq '1.1.0')
Get-Process msedge | Stop-Process -Force
Check 'program kończy pracę po zamknięciu okien' (Until { -not (Get-Process Ksiazkomat -ErrorAction SilentlyContinue) } 30)
Stop-Process $www
