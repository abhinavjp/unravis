/**
 * Runs one removal and says whether the row is gone. A call that returns false or throws is a failure, so the row stays and the
 * person sees why. Nothing is thrown out of here: the caller only has to pick the sentence. `keepReason` gets the server's own words
 * when the server answered with a refusal (BL-744), and '' for any other failure.
 */
export async function runRemoval(remove: () => Promise<boolean>, keepReason: (why: string) => void = () => {}): Promise<'removed' | 'failed'> {
  try {
    if ((await remove()) === true) return 'removed';
    keepReason('');
  } catch (cause) {
    const refusal = cause as { status?: unknown; message?: unknown } | null;
    keepReason(typeof refusal?.status === 'number' && typeof refusal.message === 'string' ? refusal.message : '');
  }
  return 'failed';
}
