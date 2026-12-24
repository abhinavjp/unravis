package main

import "api-audit-explorer/internal/blackbox"

// The owner-run SQL grant and revoke scripts (C14). The Blackbox PRINTS these
// for the owner to run in SSMS; it never executes them — not from install-sql,
// not from remove-sql, not through the elevate helper. The SQL service runs
// under its own virtual account, so no password exists anywhere (BBX-5-01).

// The plain part is blackbox.SQLGrantScript (the Blackbox screen shows the same text for a Blackbox on another server).
const grantScript = blackbox.SQLGrantScript + `
-- VIEW ANY DATABASE is what makes the per-database file statistics (BL-119)
-- answer for every database instead of only the ones this login can already
-- see. It is a visibility right, not a data right: it names no database to
-- anyone and the Blackbox reads counts and ids only. It is inside the C8
-- ceiling, which proves only that the login holds no more SERVER-LEVEL
-- rights: the ceiling queries read the effective server rights from
-- sys.fn_my_permissions(NULL, N'SERVER') and the fixed server-role flags,
-- so a login with more server rights is refused at every connect and no
-- sample runs on an unproven connection. DATABASE-LEVEL rights are OUTSIDE
-- that server-scope proof: db_owner of one database, for example, passes it
-- unchanged. The per-database ceiling check is DEFERRED TO THE OWNER - it
-- needs a new allowlisted statement and a live SQL Server. Nothing here
-- checks it. (The optional Query Store reading below does check it, for
-- every database it opens.)
--
-- OPTIONAL, SQL Server Agent jobs (failed and running jobs). Backup age, consistency checks and damaged pages need nothing
-- extra. To record jobs, remove the leading dashes from the lines below, run them too, then restart the Blackbox SQL service.
-- Only the listed columns are granted: job messages, which can hold statement text, stay unreadable.
-- USE msdb;
-- IF NOT EXISTS (SELECT 1 FROM sys.database_principals WHERE name = N'NT SERVICE\UnravisBlackboxSql')
--     CREATE USER [NT SERVICE\UnravisBlackboxSql] FOR LOGIN [NT SERVICE\UnravisBlackboxSql];
-- GRANT SELECT ON dbo.sysjobhistory (instance_id, job_id, step_id, run_status, run_date, run_time, run_duration) TO [NT SERVICE\UnravisBlackboxSql];
-- GRANT SELECT ON dbo.sysjobactivity TO [NT SERVICE\UnravisBlackboxSql];
-- To take these job rights back later, remove that user from msdb in SSMS.
--
-- OPTIONAL, Query Store (the slowest plans of each database, numbers only, no statement text and no database name). It is off until
-- you turn it on. In each database that has Query Store on and should be read, remove the dashes, put its name in and run:
-- USE [your database];
-- IF NOT EXISTS (SELECT 1 FROM sys.database_principals WHERE name = N'NT SERVICE\UnravisBlackboxSql')
--     CREATE USER [NT SERVICE\UnravisBlackboxSql] FOR LOGIN [NT SERVICE\UnravisBlackboxSql];
-- Add no role and no other right there: a database where this login holds db_owner or other rights over the whole database is left out.
-- Then turn it on: unravis-blackbox config set sql.queryStore on`

const revokeScript = `-- Stop the service first, then run in SSMS:
-- Safe to run again: when the login is already gone there is nothing to do and no error.
IF EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'NT SERVICE\UnravisBlackboxSql')
BEGIN
    REVOKE VIEW ANY DATABASE FROM [NT SERVICE\UnravisBlackboxSql];
    REVOKE VIEW SERVER PERFORMANCE STATE FROM [NT SERVICE\UnravisBlackboxSql];
    -- SQL Server 2019 and older have no VIEW SERVER PERFORMANCE STATE: the grant
    -- used VIEW SERVER STATE there. Revoke whichever right was granted (uncomment
    -- the matching line and remove the other):
    -- REVOKE VIEW SERVER STATE FROM [NT SERVICE\UnravisBlackboxSql];
    DROP LOGIN [NT SERVICE\UnravisBlackboxSql];
END;`
