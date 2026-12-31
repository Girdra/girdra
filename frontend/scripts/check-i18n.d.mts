export type MessageUse = { key: string; params: string[] | null; where: string }
export function readSource(path: string, source: string): { uses: MessageUse[]; problems: string[] }
export function placeholders(message: string): string[]
export function checkUses(uses: MessageUse[], messages: Record<string, string>): string[]
export function compareLanguages(
  reference: Record<string, string>,
  messages: Record<string, string>,
): { missing: string[]; problems: string[] }
