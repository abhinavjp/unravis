import type { BlackboxItem } from './blackbox';
import type { DriveInfo } from './blackboxDrives';

/** What this app itself read about the recordings drive of this PC: the same numbers the drive list gives the folder step. */
export interface DriveRead { letter: string; freePercent: number; freeGB: number }

/** The drive letter of a recordings folder such as "D:\UnravisBlackbox", or '' when it has none (a share, an address). */
export const driveLetterOf = (folder?: string): string => /^([a-z]):/i.exec(folder ?? '')?.[1]?.toUpperCase() ?? '';

/** Free space of one drive as percent and GB, or undefined when the drive is not listed or its size is not known. */
export function readDrive(drives: DriveInfo[], letter: string): DriveRead | undefined {
  const found = drives.find((drive) => drive.letter.toUpperCase() === letter.toUpperCase());
  if (!found || found.freeBytes == null || !found.totalBytes) return undefined;
  return { letter: letter.toUpperCase(), freePercent: Math.round((found.freeBytes / found.totalBytes) * 1000) / 10, freeGB: Number((found.freeBytes / 1e9).toFixed(1)) };
}

/**
 * The recorder's status sometimes arrives without its free-space reading (just after it starts, or when it was too busy to answer
 * and only its files could be read). For this PC the app can read the recordings drive itself, so the card and the detail show
 * that number instead of "Not read" next to a drive size the same screen already states. The recorder's own reading always wins.
 */
export function withDriveFacts(items: BlackboxItem[], read: DriveRead | undefined, folderOf: (item: BlackboxItem) => string): BlackboxItem[] {
  if (!read) return items;
  return items.map((item) => {
    if (!item.thisPc || !item.facts || item.facts.freePercent != null || driveLetterOf(folderOf(item)) !== read.letter) return item;
    return { ...item, facts: { ...item.facts, freePercent: read.freePercent, freeGB: item.facts.freeGB ?? read.freeGB } };
  });
}
