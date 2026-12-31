// BL-1073: words of the Settings changes tab of the Blackbox on this PC.
import { CK_TEXT } from './blackboxChecksCopy';

export const CHANGES = {
  tabs: 'Blackbox',
  status: 'Status',
  tab: 'Settings changes',
  intro: 'Changes made with the recorder’s config commands, and every undo. Changes saved from these screens are not in this list. Windows asks before the list is read.',
  read: 'Show the changes',
  again: 'Read again',
  reading: 'Reading the changes…',
  none: 'No changes are recorded yet.',
  unverified: (why: string) => `This history does not check out (${why}), so nothing can be undone here.`,
  pending: 'A change did not finish, so nothing can be undone until the recorder’s next config command puts it right.',
  undo: 'Undo this change',
  ask: (seq: number) => `Put back the settings from before change ${seq}? The recorder restarts.`,
  yes: 'Put them back',
  no: 'Keep as they are',
  working: 'Putting the settings back…',
  done: 'The previous settings are back.',
  textWarning: CK_TEXT.textConsent,
  textAsk: 'Going back would keep query text again. Nothing has changed yet.',
  textYes: 'Keep query text and go back',
  results: { applied: 'Applied', rollback: 'Undone', 'rolled-back': 'Not kept: the recorder was not healthy', refused: 'Not applied', recovered: 'Undone after it did not finish' } as Record<string, string>
};
