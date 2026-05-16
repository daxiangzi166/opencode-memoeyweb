@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

echo === Building Memory Server Plugin ===
echo.

:: Build Go backend
echo [1/3] Building Go backend...
cd /d "%~dp0backend"
set GOPROXY=https://goproxy.cn,direct
call go build -ldflags="-s -w" -o "%~dp0bin\memory-server.exe" .
if %errorlevel% neq 0 (
    echo ERROR: Go build failed
    exit /b %errorlevel%
)
echo Go backend built: bin\memory-server.exe

:: Install plugin dependencies
echo.
echo [2/3] Installing plugin dependencies...
cd /d "%~dp0plugin"
if exist node_modules (
    echo Plugin dependencies already installed
) else (
    call npm install 2>nul
    if errorlevel 1 (
        call bun install 2>nul
        if errorlevel 1 (
            echo WARNING: Could not install plugin deps. Try manually: cd plugin ^&^& npm install
        )
    )
)

:: Compile TypeScript plugin
echo.
echo [3/3] Compiling TypeScript plugin...
cd /d "%~dp0plugin"
if exist node_modules\.bin\tsc (
    call node_modules\.bin\tsc
) else (
    echo WARNING: tsc not found, copying src directly
    if not exist dist mkdir dist
    copy src\index.ts dist\index.js >nul
)
echo Plugin compiled: plugin\dist\index.js

echo.
echo === Build complete! ===
echo.
echo Next steps:
echo 1. Register the plugin:
echo    code "opencode.json"
echo 2. Start OpenCode to test

endlocal
