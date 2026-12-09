@echo off
rem Lets students on the LAN reach ClassOrbit through Windows Defender Firewall.
net session >nul 2>&1
if errorlevel 1 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
netsh advfirewall firewall delete rule name="ClassOrbit" >nul 2>&1
netsh advfirewall firewall add rule name="ClassOrbit" dir=in action=allow program="%~dp0ClassOrbit.exe" enable=yes profile=any
pause
