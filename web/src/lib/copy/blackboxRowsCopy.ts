// Words of the "slow commands and operations" lists on Open charts (BL-1120). Plain text only.
export const ROWS_TEXT = {
  title: 'Redis and MongoDB: what was slow',
  hint: 'The slow Redis commands, Redis latency spikes and MongoDB operations recorded in this time range. Command names and figures only: never keys, arguments, queries or database names.',
  load: 'List slow commands and operations',
  again: 'Try again',
  reading: 'Reading the lists…',
  tooLong: 'These lists cover at most 24 hours. Pick a shorter time range.',
  failed: 'The lists could not be read.',
  noLists: 'The lists could not be read: the answer holds none. An older version may be answering.',
  incomplete: 'Some recording files could not be read, so these lists may be missing rows.',
  cut: (shown: number, total: number) => 'Showing ' + shown + ' of ' + total + ' rows, longest first.',
  cutSome: 'Some rows were left out to keep the list short.',
  mark: 'Mark on the charts',
  unmark: 'Clear the marks',
  marked: (n: number) => 'Marked ' + n + (n === 1 ? ' time' : ' times') + ' on the charts as dashed lines.',
  slow: {
    title: 'Slow Redis commands',
    none: 'No slow command was recorded in this time range. A command is listed only when Redis puts it in its slow log and the recorder is set to read that log.',
    cols: ['When', 'Command', 'Took']
  },
  latency: {
    title: 'Redis latency spikes',
    none: 'No latency spike was recorded in this time range. Redis records spikes only when its latency monitor is on.',
    cols: ['When', 'Event', 'Last', 'Highest']
  },
  mongo: {
    title: 'MongoDB operations running a second or more',
    none: 'No operation running a second or more was seen. The recorder looks at intervals, so one that started and ended between two readings is not listed. Its account may also not be allowed to see operations.',
    cols: ['First seen', 'Operation', 'Plan', 'Ran for', 'Waited for a lock', 'Yields']
  },
  redisNotRead: 'The recorder could not read Redis in this time range.',
  redisNotRecorded: 'Redis was not recorded in this time range.',
  mongoNotRead: 'The recorder could not read MongoDB in this time range.',
  mongoNotRecorded: 'MongoDB operations were not recorded in this time range.'
} as const;
