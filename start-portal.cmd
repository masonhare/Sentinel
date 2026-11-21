@echo off
setlocal
cd /d "%~dp0"
node scripts/migrate-runtime.mjs
if errorlevel 1 exit /b %errorlevel%
call npm --prefix frontend run build
if errorlevel 1 exit /b %errorlevel%
go run ./cmd/sentinel-portal %*
