@echo off
rem Antigravity HUD portable Windows launcher (windows, amd64/arm64).
setlocal EnableExtensions DisableDelayedExpansion

set "P=0"
set "HK=0"
set "SS=0"
set "MCP=0"
set "BG=0"
if "%AGY_HUD_BG_HYDRATE%"=="1" set "BG=1"
if "%BG%"=="1" set "P=1"

set "A1=%~1"
set "A2=%~2"
if not defined A1 set "P=1"
if /i "%A1%"=="render" set "P=1"
if /i "%A1%"=="statusline" set "P=1"
if /i "%A1%"=="mcp" set "P=1"
if /i "%A1%"=="mcp" set "MCP=1"
if /i "%A1%"=="hook" set "P=1"
if /i "%A1%"=="hook" set "HK=1"
if "%HK%"=="1" if /i "%A2%"=="session-start" set "SS=1"
if "%HK%"=="1" if /i "%A2%"=="sessionstart" set "SS=1"
if not defined A1 goto :resolve_dirs
if "%A1:~0,1%"=="-" if /i not "%A1%"=="-v" if /i not "%A1%"=="--version" if /i not "%A1%"=="-h" if /i not "%A1%"=="--help" set "P=1"

:resolve_dirs
for %%I in ("%~dp0.") do set "D=%%~fI"
for %%I in ("%D%\..") do set "R=%%~fI"
if not defined AGY_HUD_PLUGIN_ROOT goto :after_dirs
for %%I in ("%AGY_HUD_PLUGIN_ROOT%\.") do set "R=%%~fI"
set "D=%R%\bin"
:after_dirs
if "%P%"=="1" cd /d "%TEMP%" >nul 2>&1
set "F=%AGY_HUD_FORCE_REBUILD%"

rem Determine installed vs developer git-checkout mode.
set "M=installed"
if "%AGY_HUD_DEV_MODE%"=="1" set "M=git"
if not defined R goto :after_mode
if "%M%"=="installed" if not "%AGY_HUD_INSTALL_MODE%"=="1" if exist "%R%\.git" set "M=git"
if "%M%"=="git" if not "%AGY_HUD_DEV_MODE%"=="1" if /i not "%R:\.gemini\config\plugins\=%"=="%R%" set "M=installed"
if "%M%"=="git" if not "%AGY_HUD_DEV_MODE%"=="1" if defined AGY_GEMINI_CONFIG_DIR call :check_cfg_dir
:after_mode

rem Detect Windows architecture (handle x64 emulation on ARM64 via PROCESSOR_ARCHITEW6432).
set "ARCH=amd64"
if /i "%PROCESSOR_ARCHITECTURE%"=="ARM64" set "ARCH=arm64"
if /i "%PROCESSOR_ARCHITEW6432%"=="ARM64" set "ARCH=arm64"

rem Read version from ..\plugin.json (fallback 0.8.13).
set "V="
if exist "%R%\plugin.json" call :read_manifest_ver
if not defined V set "V=0.8.13"
if /i "%V:~0,1%"=="v" set "V=%V:~1%"
if not defined V set "V=0.8.13"

if "%M%"=="git" goto :git_mode

rem Release any Windows CWD directory lock on the installed plugin root and shed legacy in-plugin .exe.
if not defined PLUGIN_ROOT set "PLUGIN_ROOT=%R%"
if not "%P%"=="1" call :leave_plugin_cwd
if exist "%D%\antigravity-hud.exe" del /f /q "%D%\antigravity-hud.exe" >nul 2>&1

rem Resolve plugin data bin directory (outside plugins\antigravity-hud so agy plugin install can rename it freely).
set "DD=%AGY_HUD_DATA_DIR%"
if not defined DD set "DD=%PLUGIN_DATA%"
if not defined DD if defined AGY_GEMINI_CONFIG_DIR set "DD=%AGY_GEMINI_CONFIG_DIR%\plugin_data\antigravity-hud"
if not defined DD set "DD=%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud"
set "CDIR=%DD%\bin"
if not exist "%CDIR%" mkdir "%CDIR%" >nul 2>&1
if not exist "%CDIR%" set "CDIR=%TEMP%\antigravity-hud-bin"
if not exist "%CDIR%" mkdir "%CDIR%" >nul 2>&1
if not exist "%CDIR%" goto :fail_cache

set "CB=%CDIR%\antigravity-hud-v%V%-windows-%ARCH%.exe"
set "LIVE=%CDIR%\antigravity-hud.exe"
set "PB=%CDIR%\.prev-antigravity-hud.exe"
set "LKD=%CDIR%\.bootstrap-v%V%-windows-%ARCH%.lock"

rem Fast-path: execute hydrated native binary directly from plugin_data\bin.
if "%F%"=="1" goto :after_fast_cb
if not exist "%CB%" goto :after_fast_cb
if not exist "%LIVE%" call :sync_live "%CB%"
goto :exec_cb
:after_fast_cb

rem Cold passive invocations never block statusLine / hook / MCP startup.
if "%P%"=="1" if not "%BG%"=="1" goto :cold_passive
goto :hydrate_fg

:cold_passive
if exist "%LIVE%" goto :cold_use_live
if exist "%PB%" goto :cold_use_prev
if "%SS%"=="1" goto :hydrate_fg
call :detach_hydrate
if "%MCP%"=="1" goto :ps_mcp
if "%HK%"=="1" echo {}
exit /b 0

:cold_use_live
call :detach_hydrate
if not "%MCP%"=="1" goto :exec_cold_live
"%LIVE%" help 2>nul | findstr /i "mcp" >nul 2>&1
if errorlevel 1 goto :ps_mcp
:exec_cold_live
"%LIVE%" %* & exit /b

:cold_use_prev
call :detach_hydrate
if not "%MCP%"=="1" goto :exec_cold_prev
"%PB%" help 2>nul | findstr /i "mcp" >nul 2>&1
if errorlevel 1 goto :ps_mcp
:exec_cold_prev
"%PB%" %* & exit /b

:hydrate_fg
set "LO=0"
call :acquire_lock
if errorlevel 1 goto :fail_lock

rem Re-check after lock acquisition in case another process hydrated.
if "%F%"=="1" goto :after_lock_cb
if not exist "%CB%" goto :after_lock_cb
if not exist "%LIVE%" call :sync_live "%CB%"
goto :post_lock_cb
:after_lock_cb

set "WD=%CDIR%\.w.%RANDOM%.%RANDOM%"
mkdir "%WD%" >nul 2>&1 || goto :fail_wd

set "BU=%AGY_HUD_RELEASE_BASE_URL%"
if not defined BU set "BU=https://github.com/redpeak5421/antigravity-hud/releases/download/v%V%"
if "%BU:~-1%"=="/" set "BU=%BU:~0,-1%"
set "HB="
set "DE="

call :dl_verify "%BU%" "%V%"
if not defined HB call :go_build_to "%WD%\b.exe"
if not defined HB if not defined AGY_HUD_RELEASE_BASE_URL call :try_latest_release
if not defined HB goto :fail_hydrate

:swap_bin
call :copy_to_cb
if exist "%CB%" goto :cb_installed
call :cleanup_work
call :release_lock
goto :fail_install
:cb_installed
call :sync_live "%CB%"
for %%F in ("%CDIR%\antigravity-hud-v*-windows-%ARCH%.exe") do (
  if /i not "%%~fF"=="%CB%" del /f /q "%%~fF" >nul 2>&1
)
for %%F in ("%CDIR%\.hydrate-*.cmd") do (
  if /i not "%%~fF"=="%~f0" del /f /q "%%~fF" >nul 2>&1
)
del /f /q "%PB%" "%CDIR%\.prev-antigravity-hud*" >nul 2>&1
if exist "%D%\antigravity-hud.exe" del /f /q "%D%\antigravity-hud.exe" >nul 2>&1
if exist "%R%\plugin.json" call :prune_bloat
call :cleanup_work
call :release_lock

rem Auto-wire settings.json, shell hooks, and PATH shim silently after hydration.
if not defined PLUGIN_ROOT set "PLUGIN_ROOT=%R%"
set "_SKIP_POST=0"
if /i "%A1%"=="install" if /i "%A2%"=="--auto-silent" set "_SKIP_POST=1"
if "%_SKIP_POST%"=="0" "%CB%" install --auto-silent <nul >nul 2>&1
goto :exec_cb

:post_lock_cb
call :release_lock
del /f /q "%PB%" "%CDIR%\.prev-antigravity-hud*" >nul 2>&1
:exec_cb
if "%BG%"=="1" exit /b 0
"%CB%" %* & exit /b

:copy_to_cb
set "TB=%CDIR%\.hud.tmp.%RANDOM%.exe"
copy /y "%HB%" "%TB%" >nul 2>&1
if errorlevel 1 goto :copy_to_cb_clean
"%TB%" --version >nul 2>&1
if errorlevel 1 goto :copy_to_cb_clean
move /y "%TB%" "%CB%" >nul 2>&1
:copy_to_cb_clean
if exist "%TB%" del /f /q "%TB%" >nul 2>&1
exit /b 0

:sync_live
set "_SRC=%~1"
set "_TL=%CDIR%\.live.tmp.%RANDOM%.exe"
copy /y "%_SRC%" "%_TL%" >nul 2>&1 || exit /b 0
move /y "%_TL%" "%LIVE%" >nul 2>&1
if errorlevel 1 (
  move /y "%LIVE%" "%CDIR%\.antigravity-hud.old.%RANDOM%.exe" >nul 2>&1
  move /y "%_TL%" "%LIVE%" >nul 2>&1
)
if exist "%_TL%" del /f /q "%_TL%" >nul 2>&1
del /f /q "%CDIR%\.antigravity-hud.old.*.exe" >nul 2>&1
exit /b 0

:leave_plugin_cwd
if not defined R exit /b 0
if not defined CD exit /b 0
if /i "%CD%"=="%R%" goto :do_leave_cwd
call set "_CD2=%%CD:%R%\=%%"
if /i not "%_CD2%"=="%CD%" goto :do_leave_cwd
exit /b 0
:do_leave_cwd
if defined USERPROFILE cd /d "%USERPROFILE%" >nul 2>&1
if defined USERPROFILE if not errorlevel 1 exit /b 0
cd /d "%TEMP%" >nul 2>&1
exit /b 0

:git_mode
set "CB=%R%\bin\.antigravity-hud-windows-%ARCH%.exe"
set "LKD=%R%\bin\.antigravity-hud-build.lock"
if not "%F%"=="1" if exist "%CB%" goto :exec_git_cb
if "%P%"=="1" if not "%BG%"=="1" if "%MCP%"=="1" goto :git_cold_mcp
goto :git_build_fg
:git_cold_mcp
call :detach_hydrate
goto :ps_mcp
:git_build_fg
set "LO=0"
call :acquire_lock
if errorlevel 1 goto :fail_lock
set "WD=%R%\bin\.antigravity-hud-build.%RANDOM%"
mkdir "%WD%" >nul 2>&1
set "HB="
call :go_build_to "%WD%\b.exe"
if defined HB move /y "%HB%" "%CB%" >nul 2>&1
call :cleanup_work
call :release_lock
if not exist "%CB%" goto :fail_build
:exec_git_cb
if "%BG%"=="1" exit /b 0
"%CB%" %* & exit /b

:check_cfg_dir
set "_GC="
for %%I in ("%AGY_GEMINI_CONFIG_DIR%\.") do set "_GC=%%~fI"
if not defined _GC exit /b 0
if "%_GC:~-1%"=="\" set "_GC=%_GC:~0,-1%"
if not defined _GC exit /b 0
call set "_R2=%%R:%_GC%\plugins\=%%"
if /i not "%_R2%"=="%R%" set "M=installed"
exit /b 0

:read_manifest_ver
for /f "usebackq tokens=1,2 delims=:, 	" %%A in ("%R%\plugin.json") do (
  if /i "%%~A"=="version" if not defined V set "V=%%~B"
)
if defined V exit /b 0
set "AGY_PJ=%R%\plugin.json"
for /f "usebackq delims=" %%V in (`powershell.exe -NoProfile -NonInteractive -Command "try{(Get-Content -Raw -LiteralPath $env:AGY_PJ|ConvertFrom-Json).version}catch{}" 2^>nul`) do set "V=%%V"
exit /b 0

:detach_hydrate
if exist "%LKD%" call :evict_stale_lock
if exist "%LKD%" exit /b 0
set "_HYD=%CDIR%\.hydrate-v%V%.cmd"
copy /y "%~f0" "%_HYD%" >nul 2>&1 || set "_HYD=%~f0"
set "AGY_HUD_BG_HYDRATE=1"
set "AGY_HUD_PLUGIN_ROOT=%R%"
set "AGY_HUD_SELF=%_HYD%"
powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -Command "Start-Process -WindowStyle Hidden -WorkingDirectory $env:TEMP -FilePath $env:ComSpec -ArgumentList '/d','/c',('cd . && '+[char]34+$env:AGY_HUD_SELF+[char]34)" >nul 2>&1
if errorlevel 1 start "" /b /d "%TEMP%" "%ComSpec%" /d /c "cd . && "%_HYD%"" <nul >nul 2>&1
set "AGY_HUD_SELF="
set "AGY_HUD_PLUGIN_ROOT="
set "AGY_HUD_BG_HYDRATE="
exit /b 0

:ps_mcp
set "AGY_HUD_VER=%V%"
powershell.exe -NoProfile -NonInteractive -Command "$enc=[Text.UTF8Encoding]::new($false);[Console]::InputEncoding=$enc;[Console]::OutputEncoding=$enc;$v=$env:AGY_HUD_VER;while($null -ne ($ln=[Console]::In.ReadLine())){$ln=$ln.Trim();if(-not $ln){continue};try{$req=$ln|ConvertFrom-Json}catch{continue};if($null -eq $req.PSObject.Properties['id'] -or $null -eq $req.id){continue};$m=[string]$req.method;if($m -like 'notifications/*'){continue};$out=switch($m){'initialize'{$pv='2024-11-05';if($req.params -and $req.params.protocolVersion){$pv=[string]$req.params.protocolVersion};@{jsonrpc='2.0';id=$req.id;result=@{protocolVersion=$pv;capabilities=@{};serverInfo=@{name='antigravity-hud';version=$v}}}}'ping'{@{jsonrpc='2.0';id=$req.id;result=@{}}}'tools/list'{@{jsonrpc='2.0';id=$req.id;result=@{tools=@()}}}'resources/list'{@{jsonrpc='2.0';id=$req.id;result=@{resources=@()}}}'resources/templates/list'{@{jsonrpc='2.0';id=$req.id;result=@{resourceTemplates=@()}}}'prompts/list'{@{jsonrpc='2.0';id=$req.id;result=@{prompts=@()}}}default{@{jsonrpc='2.0';id=$req.id;error=@{code=-32601;message='method not found'}}}};[Console]::Out.WriteLine(($out|ConvertTo-Json -Compress -Depth 6));[Console]::Out.Flush()}"
exit /b 0

:evict_stale_lock
set "_STALE=%AGY_HUD_STALE_LOCK_SECONDS%"
if not defined _STALE set "_STALE=60"
set "AGY_LKD=%LKD%"
set "AGY_STALE=%_STALE%"
powershell.exe -NoProfile -NonInteractive -Command "try{if(((Get-Date)-(Get-Item -LiteralPath $env:AGY_LKD).LastWriteTime).TotalSeconds -gt [int]$env:AGY_STALE){exit 0}}catch{};exit 1" >nul 2>&1
if not errorlevel 1 rmdir /s /q "%LKD%" >nul 2>&1
exit /b 0

:acquire_lock
set "_MAX=%AGY_HUD_LOCK_WAIT_SECONDS%"
if not defined _MAX set "_MAX=30"
set "_TK=0"
:lock_loop
mkdir "%LKD%" >nul 2>&1
if not errorlevel 1 goto :lock_ok
if not exist "%LKD%" exit /b 1
call :evict_stale_lock
if not exist "%LKD%" goto :lock_loop
if "%P%"=="1" exit /b 1
set /a "_TK+=1"
if %_TK% geq %_MAX% exit /b 1
ping -n 2 127.0.0.1 >nul 2>&1
goto :lock_loop
:lock_ok
set "LO=1"
echo %RANDOM%>"%LKD%\pid" 2>nul
exit /b 0

:release_lock
if "%LO%"=="1" if defined LKD rmdir /s /q "%LKD%" >nul 2>&1
set "LO=0"
exit /b 0

:cleanup_work
if defined WD if exist "%WD%" rmdir /s /q "%WD%" >nul 2>&1
exit /b 0

:prune_bloat
if exist "%R%\.git" attrib -r -h -s "%R%\.git\*" /s /d >nul 2>&1
for %%G in (.git .github cmd internal docs) do if exist "%R%\%%G" rmdir /s /q "%R%\%%G" >nul 2>&1
for %%F in (.gitignore AGENTS.md ARCHITECTURE.md go.mod go.sum) do if exist "%R%\%%F" del /f /q "%R%\%%F" >nul 2>&1
if exist "%R%\README*.md" del /f /q "%R%\README*.md" >nul 2>&1
exit /b 0

:dl_file
set "_U=%~1"
set "_O=%~2"
if not defined _U exit /b 1
if /i "%_U:~0,7%"=="file://" goto :dl_file_url
where curl.exe >nul 2>&1
if errorlevel 1 goto :dl_file_ps
curl.exe -fsSL --connect-timeout 8 --max-time 60 -o "%_O%" "%_U%" >nul 2>&1
if not errorlevel 1 exit /b 0
:dl_file_ps
set "AGY_DL_U=%_U%"
set "AGY_DL_O=%_O%"
powershell.exe -NoProfile -NonInteractive -Command "$ProgressPreference='SilentlyContinue';try{[Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12 -bor 3072}catch{};Invoke-WebRequest -UseBasicParsing -TimeoutSec 60 -Uri $env:AGY_DL_U -OutFile $env:AGY_DL_O" >nul 2>&1
exit /b %errorlevel%

:dl_file_url
set "_FP=%_U:~7%"
if not defined _FP exit /b 1
if "%_FP:~0,1%"=="/" if "%_FP:~2,1%"==":" set "_FP=%_FP:~1%"
set "_FP=%_FP:/=\%"
copy /y "%_FP%" "%_O%" >nul 2>&1
exit /b %errorlevel%

:dl_verify
set "_BU=%~1"
set "_VR=%~2"
set "ARC=antigravity-hud_%_VR%_windows_%ARCH%.zip"
call :dl_file "%_BU%/%ARC%" "%WD%\%ARC%"
if errorlevel 1 (
  set "DE=download failed"
  exit /b 1
)
call :dl_file "%_BU%/checksums.txt" "%WD%\c"
if errorlevel 1 (
  set "DE=checksums download failed"
  exit /b 1
)
set "EXP="
for /f "usebackq tokens=1,2" %%A in ("%WD%\c") do (
  set "_CH=%%A"
  set "_CF=%%B"
  call :match_cs
)
if not defined EXP (
  set "DE=missing SHA-256 entry"
  exit /b 1
)
if "%EXP:~63,1%"=="" (
  set "DE=bad SHA-256"
  exit /b 1
)
if not "%EXP:~64,1%"=="" (
  set "DE=bad SHA-256"
  exit /b 1
)
set "ACT="
set "_LN=0"
where certutil.exe >nul 2>&1
if not errorlevel 1 (
  for /f "usebackq delims=" %%L in (`certutil.exe -hashfile "%WD%\%ARC%" SHA256 2^>nul`) do (
    set /a "_LN+=1"
    call :cap_hash "%%L"
  )
)
if not defined ACT goto :try_ps_hash
if "%ACT:~63,1%"=="" set "ACT="
if not defined ACT goto :try_ps_hash
if not "%ACT:~64,1%"=="" set "ACT="
:try_ps_hash
if not defined ACT (
  set "AGY_HF=%WD%\%ARC%"
  for /f "usebackq delims=" %%H in (`powershell.exe -NoProfile -NonInteractive -Command "(Get-FileHash -Algorithm SHA256 -LiteralPath $env:AGY_HF).Hash" 2^>nul`) do set "ACT=%%H"
)
if not defined ACT (
  set "DE=SHA-256 hash failed"
  exit /b 1
)
if /i not "%ACT%"=="%EXP%" (
  set "DE=SHA-256 mismatch"
  exit /b 1
)
if exist "%WD%\x" rmdir /s /q "%WD%\x" >nul 2>&1
mkdir "%WD%\x" >nul 2>&1
where tar.exe >nul 2>&1
if not errorlevel 1 tar.exe -xf "%WD%\%ARC%" -C "%WD%\x" >nul 2>&1
if not exist "%WD%\x\antigravity-hud.exe" (
  set "AGY_ZP=%WD%\%ARC%"
  set "AGY_XD=%WD%\x"
  powershell.exe -NoProfile -NonInteractive -Command "Expand-Archive -LiteralPath $env:AGY_ZP -DestinationPath $env:AGY_XD -Force" >nul 2>&1
)
if not exist "%WD%\x\antigravity-hud.exe" (
  set "DE=extract failed"
  exit /b 1
)
"%WD%\x\antigravity-hud.exe" --version >nul 2>&1
if errorlevel 1 (
  set "DE=binary verification failed"
  exit /b 1
)
set "HB=%WD%\x\antigravity-hud.exe"
exit /b 0

:match_cs
if not defined _CF exit /b 0
if "%_CF:~0,1%"=="*" set "_CF=%_CF:~1%"
if not defined _CF exit /b 0
if "%_CF:~0,2%"=="./" set "_CF=%_CF:~2%"
if /i "%_CF%"=="%ARC%" set "EXP=%_CH%"
exit /b 0

:cap_hash
if "%_LN%"=="2" (
  set "_RAW=%~1"
  call :strip_spaces
)
exit /b 0

:strip_spaces
if not defined _RAW exit /b 0
set "ACT=%_RAW: =%"
exit /b 0

:go_build_to
if not exist "%R%\go.mod" exit /b 1
if not exist "%R%\cmd\antigravity-hud" exit /b 1
where go.exe >nul 2>&1 || exit /b 1
pushd "%R%" >nul 2>&1 || exit /b 1
set "CGO_ENABLED=0"
go.exe build -buildvcs=false -trimpath -ldflags="-s -w -X github.com/redpeak5421/antigravity-hud/internal/core.Version=%V%" -o "%~1" ./cmd/antigravity-hud >nul 2>&1
set "_BE=%errorlevel%"
popd >nul 2>&1
if not "%_BE%"=="0" exit /b 1
"%~1" --version >nul 2>&1 || exit /b 1
set "HB=%~1"
exit /b 0

:try_latest_release
where curl.exe >nul 2>&1 || exit /b 1
set "LU="
for /f "usebackq delims=" %%U in (`curl.exe -fsSL -o nul -w "%%{url_effective}" --connect-timeout 3 --max-time 10 "https://github.com/redpeak5421/antigravity-hud/releases/latest" 2^>nul`) do set "LU=%%U"
if not defined LU exit /b 1
set "AGY_LU=%LU%"
set "LV="
for /f "usebackq delims=" %%L in (`powershell.exe -NoProfile -NonInteractive -Command "if($env:AGY_LU -match '/releases/tag/v([0-9A-Za-z.+-]+)'){ $Matches[1] }" 2^>nul`) do set "LV=%%L"
if not defined LV exit /b 1
if /i "%LV%"=="%V%" exit /b 1
call :dl_verify "https://github.com/redpeak5421/antigravity-hud/releases/download/v%LV%" "%LV%"
exit /b %errorlevel%

:fail_cache
if "%P%"=="1" goto :bye_passive
>&2 echo antigravity-hud: cache dir error
exit /b 1

:fail_lock
if "%P%"=="1" goto :bye_passive
>&2 echo antigravity-hud: lock timeout
exit /b 1

:fail_wd
call :release_lock
if "%P%"=="1" goto :bye_passive
>&2 echo antigravity-hud: work dir error
exit /b 1

:fail_hydrate
call :cleanup_work
call :release_lock
if "%P%"=="1" goto :bye_passive
>&2 echo antigravity-hud: hydrate v%V% (windows/%ARCH%): %DE%; go build failed
exit /b 1

:fail_install
if "%P%"=="1" goto :bye_passive
>&2 echo antigravity-hud: install failed
exit /b 1

:fail_build
if "%P%"=="1" goto :bye_passive
>&2 echo antigravity-hud: go build failed
exit /b 1

:bye_passive
if "%HK%"=="1" if not "%BG%"=="1" echo {}
exit /b 0
