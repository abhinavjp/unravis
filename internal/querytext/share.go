package querytext

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"
)

// Share makes statement text fit to leave the host. Where Scrub removes what is known to be dangerous, Share keeps only what is known
// to be safe: SQL words from a fixed list, punctuation and ?. Every other word (table, column, database, login, a value written without
// quotes) becomes a token made with a secret key that stays on the host, so the same name still gets the same token and queries can be
// grouped and followed, but the name cannot be read or guessed without the key. A key under 16 bytes gives Withheld.
func Share(text string, key []byte) string {
	if len(key) < 16 {
		return Withheld
	}
	if len(text) > maxInput {
		text = text[:maxInput]
	}
	s, continued := shape(strings.ToValidUTF8(text, " "))
	if continued { // a hex value continued over a line: see Scrub
		return Withheld
	}
	var b strings.Builder
	token := func(word string) {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(strings.ToLower(word)))
		if last, _ := utf8.DecodeLastRuneInString(b.String()); isIdent(last) && last != '@' {
			b.WriteByte(' ')
		}
		b.WriteString("n_" + hex.EncodeToString(m.Sum(nil)[:4]))
	}
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '[': // a name kept by shape, or [?]
			end := strings.IndexByte(s[i:], ']')
			for end >= 0 && i+end+1 < len(s) && s[i+end+1] == ']' {
				next := strings.IndexByte(s[i+end+2:], ']')
				if next < 0 {
					end = -1
					break
				}
				end += next + 2
			}
			if end < 0 {
				i = len(s)
				continue
			}
			if name := s[i+1 : i+end]; name == "?" {
				b.WriteByte('?')
			} else {
				token(name)
			}
			i += end + 1
		case isIdent(r):
			j := i
			for j < len(s) {
				c, m := utf8.DecodeRuneInString(s[j:])
				if !isIdent(c) {
					break
				}
				j += m
			}
			word := s[i:j]
			if up := strings.ToUpper(word); shareKeywords[up] {
				b.WriteString(up)
			} else {
				if word[0] == '@' {
					b.WriteByte('@')
				}
				token(word)
			}
			i = j
		case r == '?' || strings.ContainsRune(sharePunct, r):
			b.WriteRune(r)
			i += n
		default:
			b.WriteByte(' ')
			i += n
		}
	}
	return cut(strings.Join(strings.Fields(b.String()), " "), DefaultMaxChars)
}

const sharePunct = "(),.;=<>+-*/%!&|^~"

var shareKeywords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`SELECT INSERT UPDATE DELETE MERGE WITH SET DECLARE IF ELSE WHILE BEGIN END CREATE ALTER DROP TRUNCATE USE
		PRINT RAISERROR WAITFOR DELAY GRANT REVOKE DENY DBCC BACKUP RESTORE DATABASE TABLE INDEX VIEW PROCEDURE PROC FUNCTION TRIGGER LOGIN
		USER PASSWORD FROM WHERE AND OR NOT JOIN INNER LEFT RIGHT FULL CROSS OUTER APPLY ON GROUP ORDER BY HAVING UNION EXCEPT INTERSECT
		VALUES INTO TOP DISTINCT OPTION RECOMPILE RETURN TRY CATCH COMMIT ROLLBACK SAVE BULK OPEN CLOSE FETCH NEXT DEALLOCATE CURSOR
		CASE WHEN THEN AS IS IN EXISTS BETWEEN LIKE ALL ANY SOME FOR TRAN TRANSACTION EXEC EXECUTE NULL ASC DESC OVER PARTITION OFFSET
		ROWS ONLY COUNT SUM MIN MAX AVG ISNULL COALESCE CAST CONVERT GETDATE GETUTCDATE DATEADD DATEDIFF ROW_NUMBER RANK NOLOCK
		ROWLOCK UPDLOCK HOLDLOCK READPAST TABLOCK INT BIGINT BIT DECIMAL NUMERIC VARCHAR NVARCHAR CHAR NCHAR DATETIME DATETIME2 DATE
		OUTPUT INSERTED DELETED PIVOT UNPIVOT DEFAULT`) {
		shareKeywords[w] = true
	}
}
