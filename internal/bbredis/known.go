package bbredis

import "strings"

// The fixed word lists of the privacy review of the series rows (GAP-06, BL-1051). A Redis command name or a latency event word that is
// not in these lists is served as "other", so a name a person typed (a module command, a typo that is really a key, a pasted secret) can
// never leave through blackbox_get_events.

// coreCommands are the Redis core command names (lower case) of Redis 7.x, container commands included.
var coreCommands = wordSet(`
acl append asking auth bgrewriteaof bgsave bitcount bitfield bitfield_ro bitop bitpos blmove blmpop blpop brpop brpoplpush bzmpop bzpopmax
bzpopmin client cluster command config copy dbsize debug decr decrby del discard dump echo eval evalsha evalsha_ro eval_ro exec exists
expire expireat expiretime failover fcall fcall_ro flushall flushdb function geoadd geodist geohash geopos georadius georadius_ro
georadiusbymember georadiusbymember_ro geosearch geosearchstore get getbit getdel getex getrange getset hdel hello hexists hget hgetall
hincrby hincrbyfloat hkeys hlen hmget hmset hrandfield hscan hset hsetnx hstrlen hvals incr incrby incrbyfloat info keys lastsave latency
lcs lindex linsert llen lmove lmpop lolwut lpop lpos lpush lpushx lrange lrem lset ltrim memory mget migrate module monitor move mset
msetnx multi object persist pexpire pexpireat pexpiretime pfadd pfcount pfdebug pfmerge pfselftest ping psetex psubscribe psync pttl
publish pubsub punsubscribe quit randomkey readonly readwrite rename renamenx replconf replicaof reset restore restore-asking role rpop
rpoplpush rpush rpushx sadd save scan scard script sdiff sdiffstore select set setbit setex setnx setrange shutdown sinter sintercard
sinterstore sismember slaveof slowlog smembers smismember smove sort sort_ro spop spublish srandmember srem sscan ssubscribe strlen
subscribe substr sunion sunionstore sunsubscribe swapdb sync time touch ttl type unlink unsubscribe unwatch wait waitaof watch xack xadd
xautoclaim xclaim xdel xgroup xinfo xlen xpending xrange xread xreadgroup xrevrange xsetid xtrim zadd zcard zcount zdiff zdiffstore
zincrby zinter zintercard zinterstore zlexcount zmpop zmscore zpopmax zpopmin zrandmember zrange zrangebylex zrangebyscore zrangestore
zrank zrem zremrangebylex zremrangebyrank zremrangebyscore zrevrange zrevrangebylex zrevrangebyscore zrevrank zscan zscore zunion
zunionstore
`)

// coreSubcommands are the Redis core subcommand words that may follow "|" in a command name.
var coreSubcommands = wordSet(`
addslots addslotsrange allocator-stats bumpepoch cat channels count count-failure-reports countkeysinslot delslots delslotsrange delete
deluser dryrun doctor docs flush failover forget get getkeysinslot getname getredir getuser help id info keyslot kill list load
loadex log malloc-stats myid myshardid new nodes numpat numsub patterns peers purge pause rank replicas replicate reply reset resetstat
rewrite save set setinfo setname setslot setuser shards shardchannels shardnumsub slots stats stop tracking trackinginfo unblock
unpause usage whoami len get histogram history graph latest reset
`)

// latencyEvents are the real LATENCY event names of Redis (LATENCY LATEST).
var latencyEvents = wordSet(`
command fast-command while-blocked command-unblocking expire-cycle expire-del eviction-cycle eviction-del active-defrag-cycle
aof-write aof-write-pending-fsync aof-write-active-child aof-write-alone aof-fsync-always aof-fsync-everysec aof-fstat aof-rename
aof-rewrite-diff-write fork rdb-unlink-temp-file
`)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// KnownCommand returns the Redis command name when it is a core command (case folded, with an optional "|subcommand" that is itself a
// core subcommand word), else "other".
func KnownCommand(name string) string {
	name = strings.ToLower(name)
	base, sub, hasSub := strings.Cut(name, "|")
	if !coreCommands[base] {
		return "other"
	}
	if !hasSub {
		return base
	}
	if coreSubcommands[sub] {
		return base + "|" + sub
	}
	return "other"
}

// KnownLatencyEvent returns the latency event name when it is one of the real Redis LATENCY event names, else "other".
func KnownLatencyEvent(ev string) string {
	ev = strings.ToLower(ev)
	if latencyEvents[ev] {
		return ev
	}
	return "other"
}
