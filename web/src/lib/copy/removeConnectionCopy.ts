// The words for removing a saved connection, shared by the Connections drawer and the SQL Server form (W-16).
export const REMOVE_TEXT = {
  button: 'Remove',
  ask: 'Remove this saved connection? Its saved password is removed too.',
  yes: 'Remove',
  keep: 'Keep',
  busy: 'Removing…',
  failed: 'The saved connection could not be removed. It is still on the list. Try again.',
  /** Comes before the server's own reason (BL-744). */
  stillListed: 'The saved connection could not be removed. It is still on the list.'
} as const;
