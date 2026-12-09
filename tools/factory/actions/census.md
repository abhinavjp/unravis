# Cloud thread census

When a Claude session on the PC already calls `list_threads`, convert the returned threads to a JSON array containing only `title`, `state`, and `lastActivity` for each thread. Use nonempty strings for title and state and UTC timestamps for lastActivity. Include every thread returned; do not invent missing values.

Pass the array to `factory census --from <file>` or pipe it to `factory census --from stdin`. The command records the observation time locally. Do not schedule an AI call just to collect a census.

Warning: an empty list means the list call returned nothing; it does not establish why.
