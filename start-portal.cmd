@echo off
setlocal
cd /d "%~dp0"
call npm --prefix frontend run build
if errorlevel 1 exit /b %errorlevel%
go run ./cmd/sentinel-portal %*
