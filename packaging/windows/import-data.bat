@echo off
rem Drag a ClassOrbit backup (.db) or data folder onto this file to import it.
"%~dp0ClassOrbit.exe" import %*
pause
