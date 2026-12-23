/** Where a sent action waits until its result is known. */
export const preparedActionKey = (campaignId: string, actorId: string) => `edda:prepared-action:${campaignId}:${actorId}`;

/** Why another action can't be prepared now, or null when it can. */
export function preparedActionProblem(campaignId: string, actorId: string): string | null {
  try {
    return sessionStorage.getItem(preparedActionKey(campaignId, actorId)) ? 'Resolve the previous prepared action in Character before preparing another.' : null;
  } catch {
    return 'This browser cannot retain a prepared action. Use Character to continue.';
  }
}
