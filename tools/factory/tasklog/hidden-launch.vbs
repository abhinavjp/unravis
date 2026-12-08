' Runs a command line with no window and waits for it; exits with its exit code.
' wscript.exe //B //Nologo hidden-launch.vbs <exe> <args...>
' wscript is a GUI-subsystem program, so no console is ever created.
Option Explicit

Dim args, i, arg, line, shell, code
Set args = WScript.Arguments
If args.Count = 0 Then WScript.Quit(2)

line = ""
For i = 0 To args.Count - 1
  arg = args(i)
  arg = Replace(arg, """", "\""")
  If Len(arg) = 0 Or InStr(arg, " ") > 0 Then arg = """" & arg & """"
  If i > 0 Then line = line & " "
  line = line & arg
Next

Set shell = CreateObject("WScript.Shell")
On Error Resume Next
code = shell.Run(line, 0, True)
If Err.Number <> 0 Then WScript.Quit(127)
On Error GoTo 0
WScript.Quit(code)
