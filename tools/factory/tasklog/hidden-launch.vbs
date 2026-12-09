' Runs a command line with no window and waits for it; exits with its exit code.
' wscript.exe //B //Nologo hidden-launch.vbs <exe> <args...>
' wscript is a GUI-subsystem program, so no console is ever created.
Option Explicit

Dim args, i, arg, line, shell, code
Set args = WScript.Arguments
If args.Count = 0 Then WScript.Quit(2)

' Mirrors quoteArg() in lib/tasklog.mjs (CommandLineToArgvW rules).
Function QuoteArg(arg)
  Dim out, slashes, j, ch
  If Len(arg) = 0 Or InStr(arg, " ") > 0 Or InStr(arg, vbTab) > 0 Or InStr(arg, """") > 0 Then
    out = """"
    slashes = 0
    For j = 1 To Len(arg)
      ch = Mid(arg, j, 1)
      If ch = "\" Then
        slashes = slashes + 1
      ElseIf ch = """" Then
        out = out & String(slashes * 2 + 1, "\") & """"
        slashes = 0
      Else
        If slashes > 0 Then
          out = out & String(slashes, "\")
          slashes = 0
        End If
        out = out & ch
      End If
    Next
    If slashes > 0 Then out = out & String(slashes * 2, "\")
    QuoteArg = out & """"
  Else
    QuoteArg = arg
  End If
End Function

line = ""
For i = 0 To args.Count - 1
  arg = QuoteArg(args(i))
  If i > 0 Then line = line & " "
  line = line & arg
Next

Set shell = CreateObject("WScript.Shell")
On Error Resume Next
code = shell.Run(line, 0, True)
If Err.Number <> 0 Then WScript.Quit(127)
On Error GoTo 0
WScript.Quit(code)
