package blackbox

// SQLGrantScript is the plain part of the owner-run SQL grant: what an administrator runs in SSMS so the recorder's own Windows
// login can read SQL Server. The Blackbox never runs it. The recorder program prints it (with a longer comment under it) and the
// Blackbox screen shows the same text for a Blackbox on another server, so there is one wording (BBFLOW-8).
const SQLGrantScript = `-- Run in SSMS as an admin. The Blackbox never runs this for you.
-- Safe to run again: the login is only created when it is missing, and a repeat GRANT changes nothing.
IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'NT SERVICE\UnravisBlackboxSql')
    CREATE LOGIN [NT SERVICE\UnravisBlackboxSql] FROM WINDOWS WITH DEFAULT_DATABASE=master;
GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\UnravisBlackboxSql];
-- SQL Server 2019 and older: use VIEW SERVER STATE instead.
GRANT VIEW ANY DATABASE TO [NT SERVICE\UnravisBlackboxSql];`
